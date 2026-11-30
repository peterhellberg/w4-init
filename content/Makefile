TITLE="w4-zig-cart"
NAME=w4-zig-cart
ARCHIVE=${NAME}.zip
GAME_URL=https://${HOSTNAME}/${NAME}
SERVER_PATH=~/public_html/${NAME}
HOSTNAME=localhost
BACKUP_PATH=/tmp/

W4 := npx --loglevel=error --yes wasm4

.PHONY: all watch run clean bundle backup deploy

all:
	zig build

watch:
	zig build --watch --debounce 50 --error-style minimal

run:
	zig build run

clean:
	rm -rf .zig-cache zig-out bundle zig-pkg

bundle: all
# HTML
	@${W4} bundle zig-out/bin/cart.wasm --title ${TITLE} --html bundle/${NAME}.html
# Linux (ELF)
	@${W4} bundle zig-out/bin/cart.wasm --title ${TITLE} --linux bundle/${NAME}.elf
# Windows (PE32+)
	@${W4} bundle zig-out/bin/cart.wasm --title ${TITLE} --windows bundle/${NAME}.exe
	@cp zig-out/bin/cart.wasm bundle/${NAME}.wasm
	@rm -f bundle/${ARCHIVE}
	@zip -juq bundle/${ARCHIVE} bundle/${NAME}.html bundle/${NAME}.elf bundle/${NAME}.exe bundle/${NAME}.wasm
	@echo "✔ Updated bundle/${ARCHIVE}"

backup: bundle
	@mkdir -p ${BACKUP_PATH}/${NAME}
	@cp bundle/${NAME}.* ${BACKUP_PATH}/${NAME}/
	@cp build.zig* ${BACKUP_PATH}/${NAME}/
	@cp -R src ${BACKUP_PATH}/${NAME}/
	@echo "✔ Backed up to ${BACKUP_PATH}/${NAME}"

deploy: bundle
	@ssh ${HOSTNAME} 'mkdir -p ${SERVER_PATH}'
	@scp -q bundle/${NAME}.html ${HOSTNAME}:${SERVER_PATH}/index.html
	@scp -q bundle/${NAME}.wasm ${HOSTNAME}:${SERVER_PATH}/${NAME}.wasm
	@echo "✔ Updated ${NAME} on ${GAME_URL}"
	@scp -q build.zig* ${HOSTNAME}:${SERVER_PATH}/
	@scp -qr src ${HOSTNAME}:${SERVER_PATH}/
	@echo "✔ Sources ${GAME_URL}/src/"
	@scp -q bundle/${ARCHIVE} ${HOSTNAME}:${SERVER_PATH}/${ARCHIVE}
	@echo "✔ Archive ${GAME_URL}/${ARCHIVE}"
