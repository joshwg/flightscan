# FlightScan API

This backend provides:

- SQLite-backed storage for users and tracked flight searches
- A daily scheduler seam for automated price checks
- Placeholder SMS and email notification senders
- A small REST API for the web and mobile clients

## Endpoints

- `GET /health`
- `GET /api/users`
- `POST /api/users`
- `GET /api/users/{userID}/searches`
- `POST /api/users/{userID}/searches`
- `GET /api/searches/{searchID}`
- `POST /api/searches/{searchID}/run`

The search runner currently uses mock pricing data so the rest of the product can be built before wiring a real fares provider.