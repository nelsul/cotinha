#!/bin/sh
# Redraws the app icons (default, dark and tinted, for iOS 18+ home screens) and the launch screen's mark with
# headless Chrome, from the ring and dot of web/static/favicon.svg. The default icon is the favicon full bleed (iOS
# rounds the corners itself); dark and tinted ones are the mark alone, on the background the system draws.
set -eu
cd "$(dirname "$0")"
chrome="${CHROME:-/Applications/Google Chrome.app/Contents/MacOS/Google Chrome}"
icons=../App/App/Assets.xcassets/AppIcon.appiconset
launch=../App/App/Assets.xcassets/LaunchLogo.imageset
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
mark='<g transform="translate(32 32) scale(0.82) translate(-32 -32)"><circle cx="32" cy="32" r="18" fill="none" stroke="%s" stroke-width="7"/><circle cx="45" cy="45" r="5" fill="%s"/></g>'
svg() { # file, background ("" for none), mark color
	bg=""
	[ -n "$2" ] && bg="<rect width=\"64\" height=\"64\" fill=\"$2\"/>"
	printf "<svg xmlns=\"http://www.w3.org/2000/svg\" viewBox=\"0 0 64 64\">%s$mark</svg>" "$bg" "$3" "$3" > "$tmp/$1"
}
render() { # svg, out, size
	printf '<!doctype html><style>html,body{margin:0;background:transparent;overflow:hidden}img{display:block;width:%spx;height:%spx}</style><img src="%s">' \
		"$3" "$3" "file://$tmp/$1" > "$tmp/page.html"
	"$chrome" --headless=new --disable-gpu --hide-scrollbars --user-data-dir="$tmp/profile" --force-device-scale-factor=1 \
		--default-background-color=00000000 --window-size="$3,$3" \
		--screenshot="$PWD/$2" "file://$tmp/page.html" >/dev/null 2>&1
}
svg icon.svg '#0B0F0D' '#C6F432'
svg dark.svg '' '#C6F432'
# Tinted: the system colors it by brightness, so the mark goes light gray.
svg tinted.svg '' '#E6E6E6'
render icon.svg "$icons/AppIcon.png" 1024
render dark.svg "$icons/AppIcon-dark.png" 1024
render tinted.svg "$icons/AppIcon-tinted.png" 1024
# The launch screen: the mark at 120 pt.
render dark.svg "$launch/LaunchLogo@2x.png" 240
render dark.svg "$launch/LaunchLogo@3x.png" 360
echo "icons written to $icons/ and $launch/"
