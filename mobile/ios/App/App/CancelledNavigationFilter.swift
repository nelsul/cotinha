import WebKit

/// Sits in front of Capacitor's navigation delegate. With `server.errorPath` set, Capacitor loads the
/// offline page on every failed navigation, including one that was only cancelled: a second
/// `location.href` before the first lands (two 401s on resume), or a retry tapped twice. Nothing is wrong
/// with the connection then, so those failures stop here; everything else goes on to Capacitor.
final class CancelledNavigationFilter: NSObject, WKNavigationDelegate {
	private weak var capacitor: WKNavigationDelegate?

	init(forwardingTo capacitor: WKNavigationDelegate) {
		self.capacitor = capacitor
	}

	/// NSURLErrorCancelled, and WebKit's "frame load interrupted" (102): another load took over.
	static func isCancellation(_ error: Error) -> Bool {
		let e = error as NSError
		return (e.domain == NSURLErrorDomain && e.code == NSURLErrorCancelled)
			|| (e.domain == "WebKitErrorDomain" && e.code == 102)
	}

	func webView(_ webView: WKWebView, didFailProvisionalNavigation navigation: WKNavigation!, withError error: Error) {
		if Self.isCancellation(error) { return }
		capacitor?.webView?(webView, didFailProvisionalNavigation: navigation, withError: error)
	}

	func webView(_ webView: WKWebView, didFail navigation: WKNavigation!, withError error: Error) {
		if Self.isCancellation(error) { return }
		capacitor?.webView?(webView, didFail: navigation, withError: error)
	}

	// Every other delegate method is Capacitor's: WebKit asks which ones exist when the delegate is set,
	// so answer for Capacitor's handler too, and hand those calls on to it.
	override func responds(to aSelector: Selector!) -> Bool {
		super.responds(to: aSelector) || (capacitor?.responds(to: aSelector) ?? false)
	}

	override func forwardingTarget(for aSelector: Selector!) -> Any? {
		if let capacitor, capacitor.responds(to: aSelector) { return capacitor }
		return super.forwardingTarget(for: aSelector)
	}
}
