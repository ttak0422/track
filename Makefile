# Publish a read-only snapshot. The vault stays outside the document root.
SITE_OUT ?= _site
SITE_VAULT ?= docs/help
SITE_CACHE ?= .site-cache
SITE_ORIGIN ?=
SITE_BASE ?= /
SITE_SHARE ?= false
SITE_CALENDAR ?= false
SITE_REJECT_CONFIDENTIAL ?= false
SITE_PORT ?= 8000
SITE_APPS ?= $(if $(filter docs/help,$(SITE_VAULT)),counter)

.PHONY: help site site-serve
help:
	@echo 'make site        Build the read-only site from $(SITE_VAULT) into $(SITE_OUT)'
	@echo 'make site-serve  Preview that output on localhost'

web/node_modules/.track-deps-ready: web/package.json web/package-lock.json
	cd web && npm ci && touch node_modules/.track-deps-ready

site: web/node_modules/.track-deps-ready
	cd web && npx tsc -b
	cd web && SITE_BASE="$(SITE_BASE)" npx vite build --outDir dist-static
	cd web && SITE_BASE="$(SITE_BASE)" npx vite build --ssr src/entry-server.tsx --outDir dist-server
	@if [ "$(SITE_REJECT_CONFIDENTIAL)" = false ] && [ "$(abspath $(SITE_OUT))" = "$(CURDIR)/_site" ]; then \
		rm -rf ./_site; \
	fi
	TRACK_VAULT="$(SITE_VAULT)" TRACK_CACHE_DIR="$(SITE_CACHE)" go run ./cmd/track export-site --all \
		$(if $(strip $(SITE_APPS)),--app "$(SITE_APPS)") --out "$(SITE_OUT)" --base-url "$(SITE_ORIGIN)" \
		--calendar="$(SITE_CALENDAR)" --share="$(SITE_SHARE)" --reject-confidential="$(SITE_REJECT_CONFIDENTIAL)" \
		--frontend web/dist-static
	node web/scripts/prerender.mjs "$(SITE_OUT)" web/dist-server/entry-server.js

site-serve:
	@test -f "$(SITE_OUT)/index.html" && test -d "$(SITE_OUT)/data" || { echo 'Run make site first'; exit 1; }
	python3 -m http.server --bind 127.0.0.1 --directory "$(SITE_OUT)" "$(SITE_PORT)"
