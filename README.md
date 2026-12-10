# Notes API

A REST API for managing personal notes and categories.

The project provides user registration and authentication with JWT, along with protected endpoints for creating, retrieving, updating, and deleting notes and categories. It also supports filtering, sorting, pagination, and batch operations.

## Tech Stack

- Go
- MySQL
- Docker and Docker Compose
- JWT
- Swagger

## Features

- User registration and login
- JWT-based authentication
- CRUD operations for notes and categories
- Batch creation, update, and deletion
- Sharing notes with other users with `read` or `edit` access
- Filtering notes by content, category, and dates
- Filtering categories by name and dates
- Pagination and sorting
- Swagger API documentation
- Docker-based local setup with MySQL

## Getting Started

### Prerequisites

- Docker
- Docker Compose

### Configuration

Create a .env file in the project root:

```
DB_NAME=notes_db
DB_USER=notes_user
DB_PASS=notes_password
DB_ROOT_PASS=root_password
JWT_SECRET=your_secret_key
```

### Run the application

`docker compose up --build`

The API will be available at:

`http://localhost:8080`

MySQL will be exposed on port 3307.

### API Documentation

Swagger documentation is available after starting the application:

`http://localhost:8080/swagger/index.html`

### Main Endpoints

Method  |   Endpoint    |   Description
--------|---------------|---------------
POST    |   /register   |   Register a new user
POST	  |   /login      |   Authenticate and receive a JWT token
GET	    |   /notes	    |   Retrieve notes
POST	  |   /notes	    |   Create notes
PATCH	  |   /notes	    |   Update notes
DELETE	|   /notes	    |   Delete notes
GET     |   /notes/{id}/shares   |   List everyone a note is shared with and their access levels
PUT     |   /notes/{id}/shares/{username}   |   Share a note with a user (`read` or `edit`) or change their access level
DELETE  |   /notes/{id}/shares/{username}   |   Revoke a user's access to a note
GET     |   /notes/shared   |   Retrieve notes shared with me
PATCH   |   /notes/shared/{note_id}   |   Edit the content of a note shared with me (requires `edit` access)
DELETE  |   /notes/shared/{note_id}   |   Leave a note shared with me
GET	    |   /categories |   Retrieve categories
POST	  |   /categories |   Create categories
PATCH	  |   /categories |   Update categories
DELETE	|   /categories |   Delete categories

Protected endpoints require a **Bearer token**
