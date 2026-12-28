import ExpoModulesCore
import Engine
import Security
import LocalAuthentication
import QuickLook
import PhotosUI
import StoreKit
import UIKit
import UniformTypeIdentifiers

private enum Failure: LocalizedError {
  case unavailable, invalid, access
  // Carries the Security framework status so a failure can be diagnosed
  // without logging any credential.
  case keychain(OSStatus)
  var errorDescription: String? {
    switch self {
    case .unavailable: return "This feature is unavailable right now."
    case .invalid: return "That name or request is not valid here."
    case .access: return "The saved connection could not be read. Remove it and connect again."
    case .keychain(let status): return "The device Keychain refused the request (status \(status)). Unlock the device and try again."
    }
  }
}
private let files = FileManager.default
private let root = files.urls(for: .documentDirectory, in: .userDomainMask)[0]
private let support = files.urls(for: .applicationSupportDirectory, in: .userDomainMask)[0]
private let prefs = support.appendingPathComponent("library.json")
private let workers = DispatchQueue(label: "app.port21.engine", qos: .userInitiated, attributes: .concurrent)

private func safe(_ path: String) throws -> URL {
  let parts = path.components(separatedBy: "/")
  guard !parts.contains(where: { $0.isEmpty || $0 == "." || $0 == ".." || $0.utf8.contains(0) }) else { throw Failure.invalid }
  var file = root
  for part in parts {
    file.appendPathComponent(part)
    if (try? file.resourceValues(forKeys: [.isSymbolicLinkKey]).isSymbolicLink) == true { throw Failure.invalid }
  }
  guard file.resolvingSymlinksInPath().path.hasPrefix(root.resolvingSymlinksInPath().path + "/") else { throw Failure.invalid }
  return file
}

private func query(_ id: String) -> [String: Any] {
  [kSecClass as String: kSecClassGenericPassword, kSecAttrService as String: "app.port21.connections",
   kSecAttrAccount as String: id]
}
private func request(_ input: String) throws -> String {
  guard var params = try JSONSerialization.jsonObject(with: Data(input.utf8)) as? [String: Any] else { throw Failure.invalid }
  var external: [String: String]?
  for field in ["From", "Dest"] {
    if params[field] != nil && !(params[field] is String) { throw Failure.invalid }
    if let id = params[field] as? String {
      if id == "local" { params.removeValue(forKey: field); continue }
      var lookup = query(id)
      lookup[kSecReturnData as String] = true
      var result: CFTypeRef?
      let status = SecItemCopyMatching(lookup as CFDictionary, &result)
      guard status == errSecSuccess || status == errSecItemNotFound else { throw Failure.keychain(status) }
      guard status == errSecSuccess, let data = result as? Data else { throw Failure.access }
      guard let endpoint = try JSONSerialization.jsonObject(with: data) as? [String:String] else { throw Failure.invalid }
      if endpoint["Kind"] == "Folder" {
        guard field == "From" else { throw FolderAccess.GrantError.readOnly }
        external = endpoint
      } else {
        params[field] = endpoint
      }
    }
  }
  if let external {
    return try FolderAccess.read(external, params: params) { url in
      var scoped = params
      scoped["From"] = ["Kind":"Folder", "Base":url.path]
      return EngineRun(root.path, String(decoding: try JSONSerialization.data(withJSONObject: scoped), as: UTF8.self))
    }
  }
  return EngineRun(root.path, String(decoding: try JSONSerialization.data(withJSONObject: params), as: UTF8.self))
}

private final class Presenter: NSObject, UIDocumentPickerDelegate, QLPreviewControllerDataSource, PHPickerViewControllerDelegate {
  var pending: Promise?
  var folderID: String?
  var pickingKey = false
  var keyMaterial: String?
  // One row per picked asset. An empty Name marks an asset that was skipped
  // because its identifier was already recorded as backed up.
  var photoRows: [[String: String]] = []
  var photoSkip: Set<String> = []
  weak var previewController: QLPreviewController?
  var preview: URL?
  // Settles a picker promise whose sheet was closed without a delegate call.
  func abandon() {
    pending?.resolve(0)
    pending = nil
    pickingKey = false
    folderID = nil
  }
  func numberOfPreviewItems(in controller: QLPreviewController) -> Int { 1 }
  func previewController(_ controller: QLPreviewController, previewItemAt index: Int) -> QLPreviewItem { preview! as NSURL }
  func documentPickerWasCancelled(_ controller: UIDocumentPickerViewController) { pending?.resolve(0); pending = nil; pickingKey = false; folderID = nil }
  func documentPicker(_ controller: UIDocumentPickerViewController, didPickDocumentsAt urls: [URL]) {
    let promise = pending
    pending = nil
    if let id = folderID, let folder = urls.first {
      folderID = nil
      do {
        try FolderAccess.save(folder, record: query(id))
        promise?.resolve([folder.lastPathComponent])
      } catch { promise?.reject("folder", "Folder access could not be saved.") }
      return
    }
    if pickingKey {
      pickingKey = false
      guard let url = urls.first else { promise?.resolve(0); return }
      let scoped = url.startAccessingSecurityScopedResource()
      defer { if scoped { url.stopAccessingSecurityScopedResource() } }
      var error: NSError?
      var text: String?
      NSFileCoordinator().coordinate(readingItemAt: url, options: [], error: &error) { src in
        if let handle = try? FileHandle(forReadingFrom: src) {
          defer { try? handle.close() }
          if let data = try? handle.read(upToCount: 131073), data.count <= 131072 { text = String(data: data, encoding: .utf8) }
        }
      }
      guard let key = text, key.contains("PRIVATE KEY-----") else { promise?.reject("key","Select an SSH private key"); return }
      keyMaterial = key
      promise?.resolve(1)
      return
    }
    workers.async {
      do {
        for url in urls {
          let dst = try safe(url.lastPathComponent)
          if files.fileExists(atPath: dst.path) { throw Failure.invalid }
          try files.copyItem(at: url, to: dst)
        }
        promise?.resolve(urls.count)
      } catch { promise?.reject("import", "Import stopped. Check existing names and free space. Earlier copies remain.") }
    }
  }
  func picker(_ picker: PHPickerViewController, didFinishPicking results: [PHPickerResult]) {
    picker.dismiss(animated: true)
    let promise = pending
    pending = nil
    copyNext(results[...], count: 0, promise: promise)
  }
  private func copyNext(_ picked: ArraySlice<PHPickerResult>, count: Int, promise: Promise?) {
    var items = picked
    while let asset = items.first?.assetIdentifier, photoSkip.contains(asset) {
      photoRows.append(["Name": "", "Asset": asset])
      items = items.dropFirst()
    }
    guard let result = items.first else { promise?.resolve(photoRows); return }
    let provider = result.itemProvider
    let type = provider.hasItemConformingToTypeIdentifier(UTType.movie.identifier) ? UTType.movie : .image
    provider.loadFileRepresentation(forTypeIdentifier: type.identifier) { url, _ in
      do {
        guard let url else { throw Failure.invalid }
        // Keep the library's file name when it is usable and still free.
        var stem = (provider.suggestedName ?? "").replacingOccurrences(of: "/", with: "-").trimmingCharacters(in: .whitespacesAndNewlines)
        while stem.hasPrefix(".") { stem.removeFirst() }
        var name = stem.isEmpty ? UUID().uuidString : stem
        if !url.pathExtension.isEmpty { name += "." + url.pathExtension }
        if (try? safe(name)) == nil { name = UUID().uuidString + "." + url.pathExtension }
        if files.fileExists(atPath: try safe(name).path) { name = String(UUID().uuidString.prefix(8)) + "-" + name }
        try files.copyItem(at: url, to: safe(name))
        self.photoRows.append(["Name": name, "Asset": result.assetIdentifier ?? ""])
        self.copyNext(items.dropFirst(), count: count + 1, promise: promise)
      } catch { promise?.reject("photo", "Stopped after \(count) imports. Check available storage.") }
    }
  }
}

public class PortModule: Module {
  private let presenter = Presenter()
  private var shield: UIView?
  private var protected = false
  private var lifecycle: [NSObjectProtocol] = []
  public func definition() -> ModuleDefinition {
    Name("PortCore")
    AsyncFunction("run") { (input: String) throws -> String in try request(input) }.runOnQueue(workers)
    Function("ticket") { () -> String in UUID().uuidString }
    Function("pause") { (id: String, paused: Bool) -> Bool in EnginePause(id, paused) }
    Function("progress") { (id: String) -> Double in Double(EngineProgress(id)) }
    Function("cancel") { (id: String) in EngineCancel(id) }
    AsyncFunction("receiveShared") { () throws -> Int in
      guard let group = Bundle.main.object(forInfoDictionaryKey: "PortShareGroup") as? String,
            let container = files.containerURL(forSecurityApplicationGroupIdentifier: group) else { return 0 }
      let incoming = container.appendingPathComponent("Incoming")
      guard files.fileExists(atPath: incoming.path) else { return 0 }
      let urls = try files.contentsOfDirectory(at: incoming, includingPropertiesForKeys: nil)
      for url in urls { try files.moveItem(at: url, to: safe(url.lastPathComponent)) }
      return urls.count
    }
    Function("space") { () -> Double in
      Double((try? root.resourceValues(forKeys: [.volumeAvailableCapacityForImportantUsageKey]).volumeAvailableCapacityForImportantUsage) ?? 0)
    }
    Function("load") { () throws -> String in
      if !files.fileExists(atPath: prefs.path) { return "{}" }
      return try String(contentsOf: prefs, encoding: .utf8)
    }
    AsyncFunction("save") { (value: String) throws in
      try files.createDirectory(at: support, withIntermediateDirectories: true)
      try Data(value.utf8).write(to: prefs, options: [.atomic, .completeFileProtection])
    }
    AsyncFunction("secret") { (id: String, data: String) throws in
      var record = query(id)
      if data.isEmpty {
        let code = SecItemDelete(record as CFDictionary)
        guard code == errSecSuccess || code == errSecItemNotFound else { throw Failure.keychain(code) }
      } else {
        record[kSecAttrAccessible as String] = kSecAttrAccessibleWhenUnlockedThisDeviceOnly
        guard var object = try JSONSerialization.jsonObject(with: Data(data.utf8)) as? [String:String] else { throw Failure.invalid }
        if object["Key"] == "selected" {
          guard let key = self.presenter.keyMaterial else { throw Failure.invalid }
          object["Key"] = key
        }
        record[kSecValueData as String] = try JSONSerialization.data(withJSONObject: object)
        let status = SecItemAdd(record as CFDictionary, nil)
        guard status == errSecSuccess else { throw Failure.keychain(status) }
      }
    }
    .runOnQueue(.main)
    Function("forgetKey") { self.presenter.keyMaterial = nil }
    // Resolves "ok", "failed" or "unavailable". Unavailable means the device
    // has no passcode, so there is nothing to verify against. Callers must
    // not enable the lock in that state and must not stay locked forever.
    AsyncFunction("authenticate") { (promise: Promise) in
      let context = LAContext()
      var unavailable: NSError?
      guard context.canEvaluatePolicy(.deviceOwnerAuthentication, error: &unavailable) else {
        promise.resolve(unavailable?.code == LAError.passcodeNotSet.rawValue ? "unavailable" : "failed")
        return
      }
      context.evaluatePolicy(.deviceOwnerAuthentication, localizedReason: "Unlock port21") { success, _ in
        promise.resolve(success ? "ok" : "failed")
      }
    }
    // While the app lock is enabled, system sheets are closed when the app
    // leaves the foreground so they cannot sit above the lock screen.
    Function("protect") { (enabled: Bool) in
      DispatchQueue.main.async { self.protected = enabled }
    }
    AsyncFunction("move") { (src: String, dst: String) throws in
      let from = try safe(src), to = try safe(dst)
      if dst.hasPrefix(".Trash/") {
        try files.createDirectory(at: safe(".Trash"), withIntermediateDirectories: true)
      }
      try files.moveItem(at: from, to: to)
    }
    AsyncFunction("present") { (action: String, path: String, promise: Promise) in
      guard let vc = self.appContext?.utilities?.currentViewController() else { promise.reject("ui","No presenter"); return }
      let delegate = self.presenter
      do {
        delegate.folderID = nil
        delegate.pickingKey = false
        switch action {
        case "folder":
          let picker = UIDocumentPickerViewController(forOpeningContentTypes: [.folder], asCopy: false)
          delegate.folderID = path
          delegate.pending = promise
          picker.delegate = delegate
          vc.present(picker, animated: true)
        case "export":
          let picker = UIDocumentPickerViewController(forExporting: [try safe(path)], asCopy: true)
          vc.present(picker, animated: true)
          promise.resolve()
        case "key":
          let picker = UIDocumentPickerViewController(forOpeningContentTypes: [.data], asCopy: false)
          delegate.pickingKey = true
          delegate.pending = promise
          picker.delegate = delegate
          vc.present(picker, animated: true)
        case "files":
          delegate.pickingKey = false
          let picker = UIDocumentPickerViewController(forOpeningContentTypes: [.data], asCopy: true)
          picker.allowsMultipleSelection = true
          delegate.pending = promise
          picker.delegate = delegate
          vc.present(picker, animated: true)
        case "photos":
          delegate.photoRows = []
          // "path" optionally carries a JSON array of asset identifiers to skip.
          delegate.photoSkip = Set((try? JSONSerialization.jsonObject(with: Data(path.utf8)) as? [String]) ?? [])
          // The shared-library configuration exposes asset identifiers. The
          // picker still runs out of process and needs no library permission.
          var config = PHPickerConfiguration(photoLibrary: .shared())
          config.filter = .any(of: [.images, .videos])
          config.selectionLimit = 0
          config.preferredAssetRepresentationMode = .current
          let picker = PHPickerViewController(configuration: config)
          delegate.pending = promise
          picker.delegate = delegate
          vc.present(picker, animated: true)
        case "preview":
          delegate.preview = try safe(path)
          let ql = QLPreviewController()
          delegate.previewController = ql
          ql.dataSource = delegate
          vc.present(ql, animated: true)
          promise.resolve()
        case "share":
          let sheet = UIActivityViewController(activityItems: [try safe(path)], applicationActivities: nil)
          sheet.popoverPresentationController?.sourceView = vc.view
          sheet.popoverPresentationController?.sourceRect = CGRect(x: vc.view.bounds.midX,y: vc.view.bounds.midY,width: 1,height: 1)
          vc.present(sheet, animated: true)
          promise.resolve()
        default: throw Failure.invalid
        }
      } catch { promise.reject("file", "File unavailable") }
    }.runOnQueue(.main)
    Function("clipboard") { (text: String) in DispatchQueue.main.async {
      UIPasteboard.general.setItems([[UTType.utf8PlainText.identifier:text]], options: [.localOnly:true])
    }}
    Function("tap") { DispatchQueue.main.async { UISelectionFeedbackGenerator().selectionChanged() } }
    OnCreate {
      let center = NotificationCenter.default
      self.lifecycle = [
        center.addObserver(forName: UIApplication.willResignActiveNotification, object: nil, queue: .main) { [weak self] _ in
          guard let self, let window = self.appContext?.utilities?.currentViewController()?.view.window else { return }
          self.shield?.removeFromSuperview()
          let v = UIView(frame: window.bounds)
          v.backgroundColor = .systemBackground
          v.autoresizingMask = [.flexibleHeight, .flexibleWidth]
          window.addSubview(v)
          self.shield = v
        },
        center.addObserver(forName: UIApplication.didEnterBackgroundNotification, object: nil, queue: .main) { [weak self] _ in
          guard let self else { return }
          self.presenter.previewController?.dismiss(animated: false)
          guard self.protected, var top = self.appContext?.utilities?.currentViewController() else { return }
          while let below = top.presentingViewController { top = below }
          top.dismiss(animated: false)
          self.presenter.abandon()
        },
        center.addObserver(forName: UIApplication.didBecomeActiveNotification, object: nil, queue: .main) { [weak self] _ in
          self?.shield?.removeFromSuperview()
          self?.shield = nil
        }
      ]
    }
    OnDestroy {
      for token in self.lifecycle { NotificationCenter.default.removeObserver(token) }
      DispatchQueue.main.async { self.shield?.removeFromSuperview() }
    }
    AsyncFunction("pro") { (action: String, promise: Promise) in
      Task {
        do {
          let id = "port21.pro.lifetime"
          #if DEBUG
          // The long literal is searched for in Release binaries by scripts/ci.sh.
          if action == "port21-debug-entitlement-preview" { promise.resolve(true); return }
          #endif
          if action == "restore" { try await AppStore.sync() }
          if action == "buy" {
            guard let product = try await Product.products(for: [id]).first else { throw Failure.unavailable }
            let result = try await product.purchase()
            if case .success(let verification) = result, case .verified(let transaction) = verification {
              await transaction.finish()
            }
          }
          var iterator = StoreKit.Transaction.currentEntitlements.makeAsyncIterator()
          while let entitlement = await iterator.next() {
            if case .verified(let item) = entitlement, item.productID == id, item.revocationDate == nil { promise.resolve(true); return }
          }
          promise.resolve(false)
        } catch { promise.reject("store","Store unavailable") }
      }
    }
  }
}
