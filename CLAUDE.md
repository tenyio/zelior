# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Current state and commands

This is a requirements-only project. The product specification is [`_docs/需求文档.md`](_docs/需求文档.md); `.idea/` contains IDE metadata. There is no Go module, application source, or test suite yet, so there are no project build, lint, run, or single-test commands to use. The architecture below is planned, not implemented.

## Planned architecture

- **API layer:** Use Gin for RESTful endpoints and middleware for authentication, CORS, access logging, and trace IDs. Generate Swagger API documentation from handler code with swaggo.
- **Authorization:** JWT authenticates callers. Casbin checks the operation permissions granted to each user through their active roles and the menus assigned to those roles.
- **Persistence and operations:** Use GORM for database access. The administration API covers users, menus, roles, dictionaries for relatively stable reference data, and parameters for runtime configuration. Keep application operation logs (including exceptions) and login logs (including failures) distinct from HTTP access logs. Service monitoring exposes basic server information.
