#!/bin/sh
# Redraws the launcher icon PNGs (both adaptive layers, every density) from the two SVGs here, with headless Chrome.
# Run it after changing web/static/favicon.svg and copying its changes into foreground.svg / background.svg.
set -eu
cd "$(dirname "$0")"
chrome="${CHROME:-/Applications/Google Chrome.app/Contents/MacOS/Google Chrome}"
res=../app/src/main/res
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
for layer in foreground background; do
	for pair in mdpi:108 hdpi:162 xhdpi:216 xxhdpi:324 xxxhdpi:432; do
		density=${pair%%:*}
		size=${pair##*:}
		printf '<!doctype html><style>html,body{margin:0;background:transparent;overflow:hidden}img{display:block;width:%spx;height:%spx}</style><img src="%s">' \
			"$size" "$size" "file://$PWD/$layer.svg" > "$tmp/page.html"
		"$chrome" --headless=new --disable-gpu --hide-scrollbars --user-data-dir="$tmp/profile" --force-device-scale-factor=1 \
			--default-background-color=00000000 --window-size="$size,$size" \
			--screenshot="$PWD/$res/mipmap-$density/ic_launcher_$layer.png" "file://$tmp/page.html" >/dev/null 2>&1
	done
done
echo "icons written to $res/mipmap-*/"
