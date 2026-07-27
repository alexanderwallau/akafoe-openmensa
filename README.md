# akafoe-openmensa

An OpenMensa-compatible service for AKAFOE's canteens. It reads AKAFOE's public
meal-plan API and caches each generated menu response for 365 days.

Run with `go run . -listen 0.0.0.0`. Visit `/canteens/index.json` for the
canteen index or `/{canteen}/{YYYY-MM-DD}` for OpenMensa XML.
