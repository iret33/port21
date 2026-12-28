import UIKit
import UniformTypeIdentifiers

// Build only in the separate Share Extension target after App Group approval.
final class ShareViewController: UIViewController {
  private var started = false
  override func viewDidAppear(_ animated: Bool) {
    super.viewDidAppear(animated)
    guard !started else { return }
    started = true
    guard let items = extensionContext?.inputItems as? [NSExtensionItem],
          let group = FileManager.default.containerURL(forSecurityApplicationGroupIdentifier: "group.app.port21.mobile")
    else { fail(); return }
    let providers = items.flatMap { $0.attachments ?? [] }
    guard !providers.isEmpty else { fail(); return }
    receive(providers[...], in: group.appendingPathComponent("Incoming", isDirectory: true))
  }
  private func fail() {
    extensionContext?.cancelRequest(withError: NSError(domain: "app.port21.share", code: 1))
  }
  private func receive(_ items: ArraySlice<NSItemProvider>, in folder: URL) {
    guard let provider = items.first else {
      extensionContext?.completeRequest(returningItems: nil)
      return
    }
    guard let type = provider.registeredTypeIdentifiers.first(where: { UTType($0)?.conforms(to: .data) == true }) else { fail(); return }
    provider.loadFileRepresentation(forTypeIdentifier: type) { url, _ in
      do {
        guard let url else { throw CocoaError(.fileReadUnknown) }
        let fm = FileManager.default
        try fm.createDirectory(at: folder, withIntermediateDirectories: true)
        let staging = folder.deletingLastPathComponent().appendingPathComponent(UUID().uuidString)
        try fm.copyItem(at: url, to: staging)
        try fm.moveItem(at: staging, to: folder.appendingPathComponent(UUID().uuidString + "-" + url.lastPathComponent))
        DispatchQueue.main.async { self.receive(items.dropFirst(), in: folder) }
      } catch { DispatchQueue.main.async { self.fail() } }
    }
  }
}
