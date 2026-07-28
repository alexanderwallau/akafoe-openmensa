# akafoe-openmensa

An OpenMensa-compatible service for AKAFOE's canteens. It reads AKAFOE's public
meal-plan API and caches each generated menu response for 365 days.

Use `--cache-dir /path/to/cache` to retain fetched menus across restarts. The
directory is created automatically; cached entries expire after one year. The
provided Docker Compose configuration persists the cache in the
`akafoe-openmensa-cache` volume.

Run with `go run . -listen 0.0.0.0`. The root route (`/`) shows today's menus
in a browser-friendly overview. Visit `/canteens/index.json` for the canteen
index or `/{canteen}/{YYYY-MM-DD}` for OpenMensa XML.
