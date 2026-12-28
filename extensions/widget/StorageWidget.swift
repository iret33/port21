import WidgetKit
import SwiftUI
struct Capacity: TimelineEntry {
  let date = Date()
  let bytes: Int64?
}
struct DiskProvider: TimelineProvider {
  func placeholder(in context: Context) -> Capacity { Capacity(bytes: nil) }
  func getSnapshot(in context: Context, completion: @escaping (Capacity) -> Void) { completion(read()) }
  func getTimeline(in context: Context, completion: @escaping (Timeline<Capacity>) -> Void) {
    completion(Timeline(entries: [read()], policy: .after(Date().addingTimeInterval(3600))))
  }
  private func read() -> Capacity {
    let url = URL(fileURLWithPath: NSHomeDirectory())
    return Capacity(bytes: try? url.resourceValues(forKeys: [.volumeAvailableCapacityForImportantUsageKey]).volumeAvailableCapacityForImportantUsage)
  }
}
@main struct StorageWidget: Widget {
  var body: some WidgetConfiguration {
    StaticConfiguration(kind: "port21.capacity", provider: DiskProvider()) { entry in
      VStack(alignment: .leading, spacing: 8) {
        Label("port21", systemImage: "folder.fill").foregroundStyle(.orange)
        Text(entry.bytes.map { ByteCountFormatter.string(fromByteCount: $0, countStyle: .file) } ?? "—").font(.title2.bold()).minimumScaleFactor(0.6)
        Text("Available").font(.caption)
      }.containerBackground(.background, for: .widget)
    }.configurationDisplayName("Device storage").supportedFamilies([.systemSmall])
  }
}
