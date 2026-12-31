.PHONY: single

SINGLE_DIRS = /tmp/hubleys \
	/tmp/hubleys/users \
	/tmp/hubleys/logos \
	/tmp/hubleys/logos/fallback-logos \
	/tmp/hubleys/wallpaper

single:

	@mkdir -p $(SINGLE_DIRS)
	go generate ./internal/ui/
	go build -o hubleys ./cmd/hubleys
	SINGLE_USER_MODE=true \
	APP_CONFIG_FILE=/tmp/hubleys/config.yml \
	USERS_DIR=/tmp/hubleys/users \
	LOGOS_DIR=/tmp/hubleys/logos \
	FALLBACK_LOGOS_DIR=/tmp/hubleys/logos/fallback-logos \
	WALLPAPER_DIR=/tmp/hubleys/wallpaper \
	./hubleys