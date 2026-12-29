import Foundation
import Security

enum FolderAccess {
  enum GrantError: LocalizedError {
    case unavailable, invalid, readOnly
    var errorDescription: String? {
      switch self {
      case .unavailable: return "Folder access is no longer available. Remove the location and choose the folder again."
      case .invalid: return "That item cannot be opened from this folder."
      case .readOnly: return "This folder is read-only. Use Export to Files on a local file."
      }
    }
  }

  static func save(_ url: URL, record: [String: Any]) throws {
    guard url.startAccessingSecurityScopedResource() else { throw GrantError.unavailable }
    defer { url.stopAccessingSecurityScopedResource() }
    // On iOS a bookmark made while the picker grant is active retains the scope.
    let bookmark = try url.bookmarkData(options: [.minimalBookmark], includingResourceValuesForKeys: nil, relativeTo: nil)
    var entry = record
    entry[kSecAttrAccessible as String] = kSecAttrAccessibleWhenUnlockedThisDeviceOnly
    entry[kSecValueData as String] = try JSONSerialization.data(withJSONObject: [
      "Kind": "Folder", "Bookmark": bookmark.base64EncodedString()
    ])
    guard SecItemAdd(entry as CFDictionary, nil) == errSecSuccess else { throw GrantError.unavailable }
  }

  static func read(_ source: [String: String], params: [String: Any], perform: (URL) throws -> String) throws -> String {
    guard let op = params["Op"] as? String, ["list","tree","hash","text","edit","copy","recover"].contains(op),
          let encoded = source["Bookmark"], let data = Data(base64Encoded: encoded),
          let path = params["Path"] as? String else { throw GrantError.invalid }
    var stale = false
    let folder = try URL(resolvingBookmarkData: data, options: [.withoutUI], relativeTo: nil, bookmarkDataIsStale: &stale)
    guard !stale, folder.startAccessingSecurityScopedResource() else { throw GrantError.unavailable }
    defer { folder.stopAccessingSecurityScopedResource() }
    var target = folder
    if path != "." {
      for part in path.components(separatedBy: "/") {
        guard !part.isEmpty, part != ".", part != "..", !part.utf8.contains(0) else { throw GrantError.invalid }
        target.appendPathComponent(part)
        if try target.resourceValues(forKeys: [.isSymbolicLinkKey]).isSymbolicLink == true { throw GrantError.invalid }
      }
    }
    var coordinationError: NSError?
    var result: Result<String, Error>?
    NSFileCoordinator().coordinate(readingItemAt: target, options: [.withoutChanges], error: &coordinationError) { item in
      guard item.standardizedFileURL.path == target.standardizedFileURL.path else { return }
      result = Result { try perform(folder) }
    }
    if let error = coordinationError { throw error }
    guard let result else { throw GrantError.unavailable }
    return try result.get()
  }
}
