# GEMINI.md - PromptCraft Project Context

This document provides foundational context and instructions for AI agents interacting with the **PromptCraft** repository.

## 🚀 Project Overview

PromptCraft is a text-controlled multiplayer survival and combat game set on a 30×30 grid world rendered in 3D. Players control units entirely through typed commands (e.g., `move_up`, `attack_right`).

### Main Technologies
- **Backend:** Go (Gorilla WebSocket).
- **Frontend:** SolidJS (UI), Babylon.js (3D Graphics/WebGL2).
- **Communication:** JSON over WebSocket.
- **State Management:** In-memory on the backend; reactive signals in SolidJS on the frontend.

### Key Architecture
- **Tick-Based System:** The world state updates every 5 seconds. All queued commands are processed in priority order (Moves > Attacks).
- **Resource System:** Actions are gated by **qi (气)**. Max 10 qi, regenerates 1 per 10 seconds.
- **Stacked World State:** Tiles can hold up to two entities (e.g., a player and food).
- **Scriptable API:** Full WebSocket API for automation (see `API.md`).

---

## 🛠️ Environment & Commands

### Backend (Go)
```bash
cd backend
# Default port: 8081
go run main.go
# Custom port:
PORT=9000 go run main.go
```

### Frontend (SolidJS)
```bash
cd frontend
npm install
# Default port: 5173, proxying to backend at 8081
npm run dev
# Custom dev port and backend port:
PORT=3000 VITE_BACKEND_PORT=9000 npm run dev
```

### Full Stack (Production-like)
The backend serves the frontend from `frontend/dist/`.
```bash
cd frontend && npm run build && cd ../backend && go run main.go
```

---

## 📏 Development Conventions

### Backend (Go)
- **Entry Point:** `backend/main.go`
- **Logic:** Located in `backend/game/`.
  - `world.go`: Grid state, tick processing, collision resolution.
  - `unit.go`: Unit state, command validation.
- **Concurrency:** Uses `sync.Mutex` for thread-safe state access.

### Frontend (SolidJS + Babylon.js)
- **Entry Point:** `frontend/src/main.tsx`.
- **3D Scene:** `frontend/src/game/BabylonScene.tsx`.
- **Networking:** `frontend/src/network/WebSocketClient.ts`.
- **Coordinate System:** Backend (x, y) maps to Frontend Vector3(x, 0.5, y). Grid is 0-29.

---

## ⚠️ Important Notes & Gotchas

1. **Model Assets:** Animal models require `Textures/colormap.png`. Load failures may result in invisible units or colored boxes.
2. **Persistence:** `localStorage` is used for `myUnitId`. If experiencing stale ID issues, clear local storage or reconnect.
3. **Port Binding:** The backend binds to port 8080.
4. **Coordinate Mapping:** Babylon.js uses Y as the vertical axis, so backend `y` coordinate maps to frontend `z` (Vector3.z).
5. **WebSocket Auth:** The first message must be an auth message: `{"type": "auth", "token": "..."}`.

---

## 🗺️ Information Map

- **API Documentation:** [API.md](API.md)
- **Architecture Deep-dive:** [ARCHITECTURE.md](ARCHITECTURE.md)
- **Version History:** [UPDATE_LOG.md](UPDATE_LOG.md)
- **Claude Guidelines:** [CLAUDE.md](CLAUDE.md)
