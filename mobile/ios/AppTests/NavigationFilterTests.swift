import Foundation
import Testing
import WebKit

/// CancelledNavigationFilter in a real web view: a load cancelled by the next one never reaches
/// Capacitor's delegate (which would open the offline page), a real failure and everything else do.
@MainActor
struct NavigationFilterTests {
	/// Stands in for Capacitor's delegate: what it was told.
	final class Recorder: NSObject, WKNavigationDelegate {
		var failures: [NSError] = []
		var finished = 0

		func webView(_ webView: WKWebView, didFailProvisionalNavigation navigation: WKNavigation!, withError error: Error) {
			failures.append(error as NSError)
		}

		func webView(_ webView: WKWebView, didFail navigation: WKNavigation!, withError error: Error) {
			failures.append(error as NSError)
		}

		func webView(_ webView: WKWebView, didFinish navigation: WKNavigation!) {
			finished += 1
		}
	}

	/// gn-test://x/slow never answers (still loading when the next load cancels it), /offline fails as
	/// with no connection, anything else is a small page.
	final class Pages: NSObject, WKURLSchemeHandler {
		var slow = 0

		func webView(_ webView: WKWebView, start task: WKURLSchemeTask) {
			guard let url = task.request.url else { return }
			switch url.path {
			case "/slow":
				slow += 1
			case "/offline":
				task.didFailWithError(URLError(.notConnectedToInternet))
			default:
				task.didReceive(URLResponse(url: url, mimeType: "text/html", expectedContentLength: -1, textEncodingName: "utf-8"))
				task.didReceive(Data("<p>ok</p>".utf8))
				task.didFinish()
			}
		}

		func webView(_ webView: WKWebView, stop task: WKURLSchemeTask) {}
	}

	let pages = Pages()

	func webView() -> WKWebView {
		let config = WKWebViewConfiguration()
		config.setURLSchemeHandler(pages, forURLScheme: "gn-test")
		return WKWebView(frame: CGRect(x: 0, y: 0, width: 100, height: 100), configuration: config)
	}

	func load(_ web: WKWebView, _ path: String) {
		web.load(URLRequest(url: URL(string: "gn-test://x" + path)!))
	}

	func wait(until done: () -> Bool) async throws {
		for _ in 0..<200 where !done() {
			try await Task.sleep(nanoseconds: 25_000_000)
		}
		#expect(done(), "timed out")
	}

	@Test func dropsCancelledLoadsAndForwardsTheRest() async throws {
		// Unfiltered, the cancelled load reaches the delegate: what makes Capacitor open the offline page.
		let bare = webView()
		let plain = Recorder()
		bare.navigationDelegate = plain
		load(bare, "/slow")
		try await wait { pages.slow == 1 }
		load(bare, "/page")
		try await wait { plain.finished == 1 }
		#expect(plain.failures.contains { CancelledNavigationFilter.isCancellation($0) }, "\(plain.failures)")

		let web = webView()
		let capacitor = Recorder()
		let filter = CancelledNavigationFilter(forwardingTo: capacitor)
		web.navigationDelegate = filter
		load(web, "/slow")
		try await wait { pages.slow == 2 }
		load(web, "/page")
		// didFinish, which the filter doesn't implement, still reaches Capacitor.
		try await wait { capacitor.finished == 1 }
		#expect(capacitor.failures.isEmpty, "\(capacitor.failures)")

		// A real failure goes through.
		load(web, "/offline")
		try await wait { !capacitor.failures.isEmpty }
		#expect(capacitor.failures.first?.code == URLError.notConnectedToInternet.rawValue)
		// The web view holds its delegate weakly, and the filter holds Capacitor's weakly.
		withExtendedLifetime((filter, capacitor)) {}
	}

	@Test func knowsACancellation() {
		#expect(CancelledNavigationFilter.isCancellation(URLError(.cancelled)))
		#expect(CancelledNavigationFilter.isCancellation(NSError(domain: "WebKitErrorDomain", code: 102)))
		#expect(!CancelledNavigationFilter.isCancellation(URLError(.notConnectedToInternet)))
		#expect(!CancelledNavigationFilter.isCancellation(NSError(domain: "WebKitErrorDomain", code: 101)))
	}
}
