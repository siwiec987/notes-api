package api

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/siwiec987/notes-api/internal/database"
	"github.com/siwiec987/notes-api/internal/models"
	"github.com/siwiec987/notes-api/internal/sharing"
)

var sharedNotesSortColumns = []string{"id", "content", "created_at", "updated_at"}

type rowQuerier interface {
	QueryRow(query string, args ...any) *sql.Row
}

type statusError struct {
	status int
	msg    string
}

func (e statusError) Error() string { return e.msg }

func sendStatusError(w http.ResponseWriter, err error) {
	var se statusError
	if errors.As(err, &se) {
		sendError(w, se.status, se.msg)
		return
	}
	sendError(w, http.StatusInternalServerError, err.Error())
}

func noteRelation(q rowQuerier, noteID, userID int) (sharing.Relation, error) {
	var ownerID int
	var access sharing.AccessLevel
	err := q.QueryRow(`
		SELECT n.user_id, COALESCE(s.access, 0)
		FROM notes n
		LEFT JOIN note_shares s ON s.note_id = n.id AND s.user_id = ?
		WHERE n.id = ?
		FOR UPDATE`, userID, noteID).Scan(&ownerID, &access)

	switch {
	case errors.Is(err, sql.ErrNoRows):
		return sharing.NoRelation(), nil
	case err != nil:
		return sharing.NoRelation(), err
	case ownerID == userID:
		return sharing.OwnerRelation(), nil
	default:
		return sharing.RecipientRelation(access), nil
	}
}

func checkAccess(q rowQuerier, noteID, userID int, action sharing.Action) error {
	rel, err := noteRelation(q, noteID, userID)
	if err != nil {
		return statusError{http.StatusInternalServerError, "failed to verify access to note"}
	}

	switch sharing.Decide(rel, action) {
	case sharing.Allowed:
		return nil
	case sharing.Forbidden:
		return statusError{http.StatusForbidden, "forbidden"}
	default:
		return statusError{http.StatusNotFound, "note not found"}
	}
}

func (s *APIServer) authorize(w http.ResponseWriter, noteID, userID int, action sharing.Action) bool {
	err := checkAccess(s.db, noteID, userID, action)
	if err != nil {
		sendStatusError(w, err)
		return false
	}
	return true
}

//	@Summary		Share a note
//	@Description	Grant a user access to one of your notes, or change their access level. Only the note's owner can do this.
//	@Tags			shares
//	@Accept			json
//	@Produce		json
//	@Param			id			path		int					true	"Note ID"
//	@Param			username	path		string				true	"Recipient's username"
//	@Param			share		body		models.ShareRequest	true	"Access level"
//	@Success		200			{object}	models.Share		"Existing share updated"
//	@Success		201			{object}	models.Share		"New share created"
//	@Failure		400			{object}	models.ErrorResponse
//	@Failure		403			{object}	models.ErrorResponse
//	@Failure		404			{object}	models.ErrorResponse
//	@Failure		500			{object}	models.ErrorResponse
//	@Security		BearerAuth
//	@Router			/notes/{id}/shares/{username} [put]
func (s *APIServer) handlePutShare(w http.ResponseWriter, r *http.Request) {
	userID := getUserID(r)

	noteID, err := parsePathID(r, "id")
	if err != nil {
		sendError(w, http.StatusBadRequest, err.Error())
		return
	}

	if !s.authorize(w, noteID, userID, sharing.ActionManageShares) {
		return
	}

	var req models.ShareRequest
	err = json.NewDecoder(r.Body).Decode(&req)
	if err != nil {
		sendError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}
	if req.Access == sharing.AccessNone {
		sendError(w, http.StatusBadRequest, `access is required: "read" or "edit"`)
		return
	}

	username := r.PathValue("username")
	var recipientID int
	err = s.db.QueryRow("SELECT id FROM users WHERE username = ?", username).Scan(&recipientID)
	if errors.Is(err, sql.ErrNoRows) {
		sendError(w, http.StatusNotFound, "user not found")
		return
	}
	if err != nil {
		sendError(w, http.StatusInternalServerError, "failed to find user")
		return
	}
	if recipientID == userID {
		sendError(w, http.StatusBadRequest, "cannot share a note with yourself")
		return
	}

	var share models.Share
	var created bool
	err = database.WithTransaction(s.db, func(tx *sql.Tx) error {
		res, err := tx.Exec(`
			INSERT INTO note_shares (note_id, user_id, access)
			VALUES (?, ?, ?) AS new
			ON DUPLICATE KEY UPDATE access = new.access`,
			noteID, recipientID, req.Access)
		if err != nil {
			return errors.New("failed to save share")
		}

		affected, err := res.RowsAffected()
		if err != nil {
			return errors.New("could not determine affected rows")
		}
		created = affected == 1

		err = tx.QueryRow(`
			SELECT u.username, s.access, s.created_at, s.updated_at
			FROM note_shares s
			JOIN users u ON u.id = s.user_id
			WHERE s.note_id = ? AND s.user_id = ?`, noteID, recipientID).
			Scan(&share.Username, &share.Access, &share.CreatedAt, &share.UpdatedAt)
		if err != nil {
			return errors.New("failed to read saved share")
		}

		return nil
	})
	if err != nil {
		sendError(w, http.StatusInternalServerError, err.Error())
		return
	}

	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	sendResponse(w, status, share)
}

//	@Summary		List a note's shares
//	@Description	List everyone one of your notes is shared with, with their access level. Only the note's owner can do this.
//	@Tags			shares
//	@Produce		json
//	@Param			id	path		int	true	"Note ID"
//	@Success		200	{object}	models.MultipleSharesResponse
//	@Failure		400	{object}	models.ErrorResponse
//	@Failure		403	{object}	models.ErrorResponse
//	@Failure		404	{object}	models.ErrorResponse
//	@Failure		500	{object}	models.ErrorResponse
//	@Security		BearerAuth
//	@Router			/notes/{id}/shares [get]
func (s *APIServer) handleGetShares(w http.ResponseWriter, r *http.Request) {
	userID := getUserID(r)

	noteID, err := parsePathID(r, "id")
	if err != nil {
		sendError(w, http.StatusBadRequest, err.Error())
		return
	}

	if !s.authorize(w, noteID, userID, sharing.ActionManageShares) {
		return
	}

	rows, err := s.db.Query(`
		SELECT u.username, s.access, s.created_at, s.updated_at
		FROM note_shares s
		JOIN users u ON u.id = s.user_id
		WHERE s.note_id = ?
		ORDER BY s.created_at, u.username`, noteID)
	if err != nil {
		sendError(w, http.StatusInternalServerError, "failed to fetch shares")
		return
	}
	defer rows.Close()

	shares := []models.Share{}
	for rows.Next() {
		var share models.Share
		err := rows.Scan(&share.Username, &share.Access, &share.CreatedAt, &share.UpdatedAt)
		if err != nil {
			sendError(w, http.StatusInternalServerError, "failed to fetch shares")
			return
		}
		shares = append(shares, share)
	}

	err = rows.Err()
	if err != nil {
		sendError(w, http.StatusInternalServerError, "error reading shares from database")
		return
	}

	sendResponse(w, http.StatusOK, models.MultipleSharesResponse{Shares: shares})
}

//	@Summary		Revoke a share
//	@Description	Revoke a Recipient's access to one of your notes. Only the note's owner can do this.
//	@Tags			shares
//	@Produce		json
//	@Param			id			path	int		true	"Note ID"
//	@Param			username	path	string	true	"Recipient's username"
//	@Success		204
//	@Failure		400	{object}	models.ErrorResponse
//	@Failure		403	{object}	models.ErrorResponse
//	@Failure		404	{object}	models.ErrorResponse
//	@Failure		500	{object}	models.ErrorResponse
//	@Security		BearerAuth
//	@Router			/notes/{id}/shares/{username} [delete]
func (s *APIServer) handleDeleteShare(w http.ResponseWriter, r *http.Request) {
	userID := getUserID(r)

	noteID, err := parsePathID(r, "id")
	if err != nil {
		sendError(w, http.StatusBadRequest, err.Error())
		return
	}

	if !s.authorize(w, noteID, userID, sharing.ActionManageShares) {
		return
	}

	username := r.PathValue("username")
	err = database.WithTransaction(s.db, func(tx *sql.Tx) error {
		err := checkAccess(tx, noteID, userID, sharing.ActionManageShares)
		if err != nil {
			return err
		}

		res, err := tx.Exec(`
			DELETE s FROM note_shares s
			JOIN users u ON u.id = s.user_id
			WHERE s.note_id = ? AND u.username = ?`, noteID, username)
		if err != nil {
			return errors.New("failed to revoke share")
		}

		affected, err := res.RowsAffected()
		if err != nil {
			return errors.New("could not determine affected rows")
		}
		if affected == 0 {
			return statusError{http.StatusNotFound, "share not found"}
		}

		return nil
	})
	if err != nil {
		sendStatusError(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

//	@Summary		Get notes shared with me
//	@Description	Get the notes other users have shared with you, with their owner and your access level.
//	@Tags			shares
//	@Produce		json
//	@Param			content				query		string	false	"Filter notes by content (case-insensitive)"
//	@Param			created_at_start	query		string	false	"Filter by created_at >= (format: 2006-01-02 15:04:05)"
//	@Param			created_at_end		query		string	false	"Filter by created_at <= (format: 2006-01-02 15:04:05)"
//	@Param			updated_at_start	query		string	false	"Filter by updated_at >= (format: 2006-01-02 15:04:05)"
//	@Param			updated_at_end		query		string	false	"Filter by updated_at <= (format: 2006-01-02 15:04:05)"
//	@Param			access				query		string	false	"Filter by your access level"	Enums(read, edit)
//	@Param			limit				query		int		false	"Number of notes to return"
//	@Param			offset				query		int		false	"Number of notes to skip"
//	@Param			sort_by				query		string	false	"Sort by column (id, content, created_at, updated_at, default: updated_at)"
//	@Param			sort_order			query		string	false	"Sort order (ASC or DESC)"
//	@Success		200					{object}	models.MultipleSharedNotesResponse
//	@Failure		400					{object}	models.ErrorResponse
//	@Failure		500					{object}	models.ErrorResponse
//	@Security		BearerAuth
//	@Router			/notes/shared [get]
func (s *APIServer) handleGetSharedNotes(w http.ResponseWriter, r *http.Request) {
	userID := getUserID(r)

	content := strings.ToLower(r.URL.Query().Get("content"))
	createdAtStart := r.URL.Query().Get("created_at_start")
	createdAtEnd := r.URL.Query().Get("created_at_end")
	updatedAtStart := r.URL.Query().Get("updated_at_start")
	updatedAtEnd := r.URL.Query().Get("updated_at_end")
	accessStr := r.URL.Query().Get("access")
	limitStr := r.URL.Query().Get("limit")
	offsetStr := r.URL.Query().Get("offset")
	sortBy := strings.ToLower(r.URL.Query().Get("sort_by"))
	sortOrder := strings.ToUpper(r.URL.Query().Get("sort_order"))

	query := `
		SELECT id, content, created_at, updated_at, owner_username, access
		FROM (
			SELECT n.id, n.content, n.created_at, n.updated_at, u.username AS owner_username, s.access, s.user_id AS recipient_id
			FROM note_shares s
			JOIN notes n ON n.id = s.note_id
			JOIN users u ON u.id = n.user_id
		) AS shared
		WHERE recipient_id = ?
	`
	args := []any{userID}

	applyLikeFilter(&query, &args, content, "content")

	err := applyDateFilters(&query, &args, []dateFilter{
		{createdAtStart, "created_at >="},
		{createdAtEnd, "created_at <="},
		{updatedAtStart, "updated_at >="},
		{updatedAtEnd, "updated_at <="},
	})
	if err != nil {
		sendError(w, http.StatusBadRequest, err.Error())
		return
	}

	if accessStr != "" {
		access, err := sharing.ParseAccessLevel(accessStr)
		if err != nil {
			sendError(w, http.StatusBadRequest, err.Error())
			return
		}
		query += " AND access = ?"
		args = append(args, access)
	}

	applySorting(&query, sortBy, sortOrder, sharedNotesSortColumns, "updated_at")
	applyPagination(&query, &args, limitStr, offsetStr)

	rows, err := s.db.Query(query, args...)
	if err != nil {
		sendError(w, http.StatusInternalServerError, "failed to fetch shared notes")
		return
	}
	defer rows.Close()

	notes := []models.SharedNote{}
	for rows.Next() {
		var note models.SharedNote
		err := rows.Scan(&note.ID, &note.Content, &note.CreatedAt, &note.UpdatedAt, &note.OwnerUsername, &note.Access)
		if err != nil {
			sendError(w, http.StatusInternalServerError, "failed to fetch shared notes")
			return
		}
		notes = append(notes, note)
	}

	err = rows.Err()
	if err != nil {
		sendError(w, http.StatusInternalServerError, "error reading shared notes from database")
		return
	}

	sendResponse(w, http.StatusOK, models.MultipleSharedNotesResponse{Notes: notes})
}

//	@Summary		Edit a note shared with me
//	@Description	Change the content of a note shared with you. Requires `edit` access. The category cannot be changed here.
//	@Tags			shares
//	@Accept			json
//	@Produce		json
//	@Param			note_id	path		int								true	"Note ID"
//	@Param			note	body		models.SharedNotePatchRequest	true	"New content (an empty string is allowed)"
//	@Success		200		{object}	models.SharedNote
//	@Failure		400		{object}	models.ErrorResponse
//	@Failure		403		{object}	models.ErrorResponse
//	@Failure		404		{object}	models.ErrorResponse
//	@Failure		500		{object}	models.ErrorResponse
//	@Security		BearerAuth
//	@Router			/notes/shared/{note_id} [patch]
func (s *APIServer) handlePatchSharedNote(w http.ResponseWriter, r *http.Request) {
	userID := getUserID(r)

	noteID, err := parsePathID(r, "note_id")
	if err != nil {
		sendError(w, http.StatusBadRequest, err.Error())
		return
	}

	if !s.authorize(w, noteID, userID, sharing.ActionEditContent) {
		return
	}

	var req models.SharedNotePatchRequest
	err = json.NewDecoder(r.Body).Decode(&req)
	if err != nil {
		sendError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}
	if req.Content == nil {
		sendError(w, http.StatusBadRequest, "content is required")
		return
	}

	var note models.SharedNote
	err = database.WithTransaction(s.db, func(tx *sql.Tx) error {
		err := checkAccess(tx, noteID, userID, sharing.ActionEditContent)
		if err != nil {
			return err
		}

		_, err = tx.Exec("UPDATE notes SET content = ? WHERE id = ?", *req.Content, noteID)
		if err != nil {
			return errors.New("failed to update note")
		}

		err = tx.QueryRow(`
			SELECT n.id, n.content, n.created_at, n.updated_at, u.username, s.access
			FROM note_shares s
			JOIN notes n ON n.id = s.note_id
			JOIN users u ON u.id = n.user_id
			WHERE s.note_id = ? AND s.user_id = ?`, noteID, userID).
			Scan(&note.ID, &note.Content, &note.CreatedAt, &note.UpdatedAt, &note.OwnerUsername, &note.Access)
		if err != nil {
			return errors.New("failed to read updated note")
		}

		return nil
	})
	if err != nil {
		sendStatusError(w, err)
		return
	}

	sendResponse(w, http.StatusOK, note)
}

//	@Summary		Leave a note shared with me
//	@Description	Leave a note shared with you: remove your own Share, which ends your access. The note no longer appears in Shared with me.
//	@Tags			shares
//	@Produce		json
//	@Param			note_id	path	int	true	"Note ID"
//	@Success		204
//	@Failure		400	{object}	models.ErrorResponse
//	@Failure		404	{object}	models.ErrorResponse
//	@Failure		500	{object}	models.ErrorResponse
//	@Security		BearerAuth
//	@Router			/notes/shared/{note_id} [delete]
func (s *APIServer) handleLeaveSharedNote(w http.ResponseWriter, r *http.Request) {
	userID := getUserID(r)

	noteID, err := parsePathID(r, "note_id")
	if err != nil {
		sendError(w, http.StatusBadRequest, err.Error())
		return
	}

	err = database.WithTransaction(s.db, func(tx *sql.Tx) error {
		err := checkAccess(tx, noteID, userID, sharing.ActionLeave)
		if err != nil {
			return err
		}

		_, err = tx.Exec("DELETE FROM note_shares WHERE note_id = ? AND user_id = ?", noteID, userID)
		if err != nil {
			return errors.New("failed to leave share")
		}

		return nil
	})
	if err != nil {
		sendStatusError(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
