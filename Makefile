# Build the public help vault without a client application.
SITE_OUT ?= _site
SITE_VAULT ?= docs/help
SITE_CACHE ?= .site-cache
SITE_ORIGIN ?=
SITE_APPS ?= $(if $(filter docs/help,$(SITE_VAULT)),counter)

.PHONY: help site
help:
	@echo 'make site  Build static HTML from $(SITE_VAULT) into $(SITE_OUT)'

site:
	go build -o bin/track ./cmd/track
	@if [ "$(abspath $(SITE_OUT))" = "$(CURDIR)/_site" ]; then rm -rf ./_site; fi
	TRACK_VAULT="$(SITE_VAULT)" TRACK_CACHE_DIR="$(SITE_CACHE)" ./bin/track export-site --all $(if $(strip $(SITE_APPS)),--app "$(SITE_APPS)") --out "$(SITE_OUT)" --base-url "$(SITE_ORIGIN)"
