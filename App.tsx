import React, { useEffect, useRef, useState } from "react";
import {
  Alert,
  AppState,
  FlatList,
  KeyboardAvoidingView,
  Linking,
  Pressable,
  ScrollView,
  Text,
  TextInput,
  View,
  useColorScheme,
  useWindowDimensions,
  ActionSheetIOS,
  findNodeHandle,
} from "react-native";
import { SafeAreaProvider, SafeAreaView } from "react-native-safe-area-context";
import { requireNativeModule } from "expo";
import { SymbolView } from "expo-symbols";
import { StatusBar } from "expo-status-bar";
import {
  backupName,
  planFolderCopy,
  retarget,
  compare,
  bytes,
  join,
  local,
  sorted,
  unique,
  type Entry,
  type Place,
  type Ref,
} from "./logic";
import config from "./app.json";
const pages = "https://github.com/iret33/port21/blob/main/";
type SymbolName = React.ComponentProps<typeof SymbolView>["name"];
type Server = { id: string; name: string; kind: string };
type Picked = { Name: string; Asset: string };
type Job = {
  ticket?: string;
  // Photo library identifier, recorded once this upload is verified.
  asset?: string;
  recover?: boolean;
  id: string;
  src: Ref;
  dst: Place;
  status: string;
};
type Library = {
  servers: Server[];
  favorites: Ref[];
  recent: Ref[];
  jobs: Job[];
  hidden: boolean;
  paused: boolean;
  lock: boolean;
  compact: boolean;
  showRecent: boolean;
  // Keychain record IDs written before their connection was saved. Any that
  // survive a crash are deleted on the next launch.
  pending: string[];
  // Per connection: photo asset identifier to the path of its verified copy.
  backedUp: Record<string, Record<string, string>>;
};
const api = requireNativeModule<{
  run(s: string): Promise<string>;
  load(): string;
  save(s: string): Promise<void>;
  secret(id: string, s: string): Promise<void>;
  move(a: string, b: string): Promise<void>;
  present(a: string, b: string): Promise<number | string[] | Picked[]>;
  forgetKey(): void;
  receiveShared(): Promise<number>;
  space(): number;
  pause(id: string, paused: boolean): boolean;
  ticket(): string;
  progress(id: string): number;
  cancel(id: string): void;
  clipboard(s: string): void;
  tap(): void;
  authenticate(): Promise<"ok" | "failed" | "unavailable">;
  protect(enabled: boolean): void;
  pro(action: string): Promise<boolean>;
}>("PortCore");
async function run<T = void>(
  op: string,
  place: Place,
  args: object = {},
): Promise<T> {
  const res = JSON.parse(
    await api.run(
      JSON.stringify({ Op: op, From: place.id, Path: place.path, ...args }),
    ),
  );
  if (res.error) throw Error(res.error);
  return res.value;
}
function initial(): Library {
  const value: Library = {
    servers: [],
    favorites: [],
    recent: [],
    jobs: [],
    hidden: false,
    paused: false,
    lock: false,
    compact: false,
    showRecent: true,
    pending: [],
    backedUp: {},
    ...JSON.parse(api.load()),
  };
  value.jobs = value.jobs.map((j) =>
    ["Copying", "Queued"].includes(j.status)
      ? { ...j, status: "Interrupted • inspect destination" }
      : j,
  );
  return value;
}
const uid = () => Date.now().toString(36) + Math.random().toString(36).slice(2);
function attempt(f: () => unknown) {
  Promise.resolve()
    .then(f)
    .catch((e) => Alert.alert("port21", e.message || "Action unavailable"));
}
function prompt(title: string, value: string, done: (v: string) => unknown) {
  Alert.prompt(
    title,
    undefined,
    [
      { text: "Cancel", style: "cancel" },
      { text: "Continue", onPress: (v) => attempt(() => done(v || "")) },
    ],
    "plain-text",
    value,
  );
}
function options(
  title: string,
  actions: Record<string, () => unknown>,
  anchor?: number,
) {
  const names = Object.keys(actions);
  ActionSheetIOS.showActionSheetWithOptions(
    {
      title,
      options: [...names, "Cancel"],
      cancelButtonIndex: names.length,
      anchor,
    },
    (i) => {
      if (names[i]) attempt(actions[names[i]]);
    },
  );
}
const tabs = ["Home", "Browse", "Transfers", "Favorites", "Settings"];
const icons: SymbolName[] = [
  "house.fill",
  "folder.fill",
  "arrow.up.arrow.down",
  "star.fill",
  "gearshape.fill",
];
const same = (a: Place, b: Place) => a.id === b.id && a.path === b.path;
const parent = (p: string) => p.split("/").slice(0, -1).join("/") || ".";
const locate = (p: Place, e: Entry): Ref => ({
  id: p.id,
  path: join(p.path, e.Name),
  entry: e,
});
const row = { flexDirection: "row", alignItems: "center", gap: 10 } as const;
function appearance(dark: boolean) {
  return {
    bg: dark ? "#141517" : "#f6f6f8",
    surface: dark ? "#232529" : "#fff",
    text: dark ? "#f4f4f4" : "#191a1c",
    muted: dark ? "#a2a6af" : "#64666f",
    line: dark ? "#33353a" : "#dedfe4",
    accent: dark ? "#ffb447" : "#ae4a00",
  };
}
const Theme = React.createContext(appearance(true));
const useColors = () => React.useContext(Theme);
function Button({
  name,
  label,
  go,
  active = true,
  small = false,
}: {
  name: SymbolName;
  label: string;
  go: () => unknown;
  active?: boolean;
  small?: boolean;
}) {
  const c = useColors();
  const color = active ? c.accent : c.muted;
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={label}
      onPress={() => {
        api.tap();
        attempt(go);
      }}
      style={({ pressed }) => ({
        ...row,
        opacity: pressed ? 0.5 : 1,
        minWidth: 44,
        minHeight: 44,
        justifyContent: "center",
        gap: 6,
      })}
    >
      <SymbolView name={name} size={21} tintColor={color} />
      {!small && (
        <Text style={{ fontSize: 16, color, fontWeight: "500" }}>{label}</Text>
      )}
    </Pressable>
  );
}
function Line({
  icon,
  title,
  detail,
  onPress,
  more,
  active = false,
}: {
  icon: SymbolName;
  title: string;
  detail?: string;
  onPress: () => unknown;
  more?: (anchor?: number) => unknown;
  active?: boolean;
}) {
  const c = useColors();
  const ref = useRef<React.ElementRef<typeof View>>(null);
  const menu = () => more?.(findNodeHandle(ref.current) ?? undefined);
  return (
    <View
      ref={ref}
      style={{
        ...row,
        borderBottomWidth: 0.5,
        borderColor: c.line,
        backgroundColor: active ? c.surface : undefined,
      }}
    >
      <Pressable
        accessibilityRole="button"
        style={({ pressed }) => ({
          ...row,
          opacity: pressed ? 0.5 : 1,
          flex: 1,
          minHeight: 54,
          paddingVertical: 8,
        })}
        onLongPress={more ? menu : undefined}
        onPress={() => attempt(onPress)}
      >
        <SymbolView
          name={active ? "checkmark.circle.fill" : icon}
          size={25}
          tintColor={c.accent}
        />
        <View style={{ flex: 1 }}>
          <Text
            numberOfLines={2}
            style={{ color: c.text, fontSize: 16, fontWeight: "500" }}
          >
            {title}
          </Text>
          {!!detail && (
            <Text
              numberOfLines={2}
              style={{ color: c.muted, fontSize: 13, marginTop: 3 }}
            >
              {detail}
            </Text>
          )}
        </View>
      </Pressable>
      {more && (
        <Button
          small
          name="ellipsis.circle"
          label={"Actions for " + title}
          go={menu}
        />
      )}
    </View>
  );
}
function Section({ children }: { children: React.ReactNode }) {
  const c = useColors();
  return (
    <Text
      style={{
        fontSize: 20,
        fontWeight: "700",
        marginTop: 24,
        marginBottom: 6,
        color: c.text,
      }}
    >
      {children}
    </Text>
  );
}
function fileIcon(e: Entry): SymbolName {
  return e.Dir
    ? "folder.fill"
    : /\.(heic|png|jpg|jpeg|webp|gif)$/i.test(e.Name)
      ? "photo"
      : /\.zip$/i.test(e.Name)
        ? "doc.zipper"
        : /\.(mov|mp4|m4v)$/i.test(e.Name)
          ? "film"
          : /\.(js|py|ts|json|swift)$/i.test(e.Name)
            ? "chevron.left.forwardslash.chevron.right"
            : "doc.text";
}
type PaneProps = {
  p: Place;
  set: (p: Place) => void;
  lib: Library;
  version: number;
  label: string;
  actions: (f: Ref, a?: number) => void;
  open: (f: Ref) => void;
  locations: () => void;
  add: () => void;
  send?: (f: Ref[]) => void;
};
function Pane({
  p,
  set,
  lib,
  version,
  label,
  actions,
  open,
  locations,
  add,
  send,
}: PaneProps) {
  const c = useColors(),
    [rows, put] = useState<Entry[]>([]),
    [status, note] = useState(""),
    [search, filter] = useState(""),
    [sort, order] = useState("Name"),
    [desc, reverse] = useState(false),
    [tick, reload] = useState(0),
    [grid, layout] = useState(false),
    [paneWidth, resize] = useState(320),
    [selection, select] = useState<string[] | null>(null);
  useEffect(() => {
    let live = true;
    put([]);
    note("Reading folder…");
    select(null);
    run<Entry[]>("list", p)
      .then((a) => {
        if (live) {
          put(a);
          note("");
        }
      })
      .catch((e) => {
        if (live) note(e.message);
      });
    return () => {
      live = false;
    };
  }, [p.path, p.id, tick, version]);
  useEffect(() => filter(""), [p.path, p.id]);
  const shown = sorted(rows, search, lib.hidden, sort, desc);
  function toggle(n: string) {
    select((old) =>
      old?.includes(n) ? old.filter((x) => x !== n) : [...(old || []), n],
    );
  }
  return (
    <View
      onLayout={(e) => resize(e.nativeEvent.layout.width)}
      style={{ flex: 1, paddingHorizontal: 10 }}
    >
      <View style={row}>
        {p.path !== "." && (
          <Button
            name="chevron.left"
            label="Up"
            small
            go={() => set({ ...p, path: parent(p.path) })}
          />
        )}
        <Pressable
          style={{ flex: 1, minHeight: 44, justifyContent: "center" }}
          onPress={locations}
          onLongPress={() =>
            prompt("Relative folder path", p.path, (path) =>
              set({ ...p, path: path || "." }),
            )
          }
        >
          <Text
            numberOfLines={1}
            style={{ color: c.accent, fontWeight: "600" }}
          >
            {label} ⌄
          </Text>
          <Text
            numberOfLines={1}
            ellipsizeMode="head"
            style={{ color: c.muted }}
          >
            {p.path === "." ? "/" : "/" + p.path}
          </Text>
        </Pressable>
        <Button
          name="arrow.clockwise"
          small
          label="Refresh"
          go={() => reload((t) => t + 1)}
        />
        <Button name="plus" label="New" small go={add} />
      </View>
      <View style={row}>
        <TextInput
          placeholder="Search"
          placeholderTextColor={c.muted}
          value={search}
          onChangeText={filter}
          autoCapitalize="none"
          style={{
            flex: 1,
            color: c.text,
            paddingHorizontal: 12,
            minHeight: 40,
            borderRadius: 11,
            backgroundColor: c.surface,
          }}
        />
        <Button
          small
          name="arrow.up.arrow.down"
          label="Sort"
          go={() =>
            options("View and sort", {
              [grid ? "List view" : "Icon grid"]: () => layout(!grid),
              ...Object.fromEntries(
                ["Name", "Size", "Date", "Type"].map((s) => [
                  s,
                  () => order(s),
                ]),
              ),
              [desc ? "Ascending" : "Descending"]: () => reverse(!desc),
            })
          }
        />
        {send && (
          <Button
            small
            name={selection ? "xmark" : "checkmark.circle"}
            label="Select files"
            go={() => select(selection ? null : [])}
          />
        )}
      </View>
      {selection && send && (
        <View style={{ ...row, justifyContent: "space-between" }}>
          <Button
            name="checkmark"
            label="All files"
            go={() => select(shown.filter((e) => !e.Dir).map((e) => e.Name))}
          />
          <Button
            name="arrow.right"
            label={"Copy " + selection.length}
            go={() => {
              send(
                rows
                  .filter((e) => selection.includes(e.Name))
                  .map((e) => locate(p, e)),
              );
              select(null);
            }}
          />
        </View>
      )}
      <FlatList
        key={grid ? "grid" + Math.max(2, Math.floor(paneWidth / 108)) : "list"}
        numColumns={grid ? Math.max(2, Math.floor(paneWidth / 108)) : 1}
        data={shown}
        keyExtractor={(e) => (e.Dir ? "d:" : "f:") + e.Name}
        keyboardShouldPersistTaps="handled"
        ListEmptyComponent={
          <Text style={{ color: c.muted, textAlign: "center", padding: 16 }}>
            {status || (search ? "No matches" : "Empty folder")}
          </Text>
        }
        renderItem={({ item: e }) => {
          const f = locate(p, e);
          if (grid)
            return (
              <Pressable
                accessibilityRole="button"
                onLongPress={() => actions(f)}
                onPress={() =>
                  selection && !e.Dir
                    ? toggle(e.Name)
                    : e.Dir
                      ? set(f)
                      : open(f)
                }
                style={{
                  width:
                    (paneWidth - 24) / Math.max(2, Math.floor(paneWidth / 108)),
                  alignItems: "center",
                  paddingHorizontal: 6,
                  paddingVertical: 14,
                  gap: 6,
                }}
              >
                <SymbolView
                  name={
                    selection?.includes(e.Name)
                      ? "checkmark.circle.fill"
                      : fileIcon(e)
                  }
                  size={44}
                  tintColor={e.Dir ? c.accent : c.muted}
                />
                <Text
                  numberOfLines={2}
                  style={{ color: c.text, textAlign: "center", fontSize: 14 }}
                >
                  {e.Name}
                </Text>
              </Pressable>
            );
          return (
            <Line
              title={e.Name}
              icon={fileIcon(e)}
              active={!!selection?.includes(e.Name)}
              detail={
                lib.compact
                  ? undefined
                  : [
                      e.Dir ? "Folder" : bytes(e.Size),
                      e.Time ? new Date(e.Time).toLocaleDateString() : "",
                      e.Mode,
                    ]
                      .filter(Boolean)
                      .join("  ·  ")
              }
              onPress={() =>
                selection && !e.Dir ? toggle(e.Name) : e.Dir ? set(f) : open(f)
              }
              more={(a) => actions(f, a)}
            />
          );
        }}
      />
    </View>
  );
}
type Form = {
  Kind: string;
  Host: string;
  Base: string;
  User: string;
  Password: string;
  Domain: string;
  Key: string;
  Name: string;
};
function Connect({
  back,
  save,
  track,
}: {
  back: () => void;
  save: (s: Server) => void;
  track: (id: string, pending: boolean) => void;
}) {
  const c = useColors();
  const [form, update] = useState<Form>({
    Kind: "SFTP",
    Host: "",
    Base: "",
    User: "",
    Password: "",
    Domain: "",
    Key: "",
    Name: "",
  });
  useEffect(() => () => api.forgetKey(), []);
  const [busy, setBusy] = useState(false);
  const field = (key: keyof Form, hint: string, secure = false) => (
    <TextInput
      accessibilityLabel={hint}
      testID={"field-" + key}
      placeholder={hint}
      placeholderTextColor={c.muted}
      value={form[key]}
      onChangeText={(v) => update({ ...form, [key]: v })}
      autoCapitalize="none"
      autoCorrect={false}
      spellCheck={false}
      // Credentials stay in this device's Keychain only. These hints keep
      // iOS from offering to store them in the system password manager.
      autoComplete="off"
      textContentType={secure ? "oneTimeCode" : "none"}
      secureTextEntry={secure}
      style={{
        color: c.text,
        fontSize: 17,
        minHeight: 52,
        borderBottomWidth: 0.5,
        borderColor: c.line,
      }}
    />
  );
  async function submit(Pin = "") {
    if (busy) return;
    if (!form.Name.trim() || !form.Host.trim() || !form.User.trim())
      throw Error("Enter a label, server and user.");
    if (
      form.Kind === "WebDAV" &&
      !/^https:\/\/[^/@?#]+(\/[^?#]*)?$/.test(form.Host)
    )
      throw Error("Enter an HTTPS folder URL without credentials or query.");
    if (form.Kind !== "WebDAV" && /[\s/@]/.test(form.Host))
      throw Error("Enter host or host:port.");
    if (form.Kind === "S3" && (!form.Base.trim() || !form.Password))
      throw Error("Enter a bucket and secret access key.");
    const id = uid();
    setBusy(true);
    try {
      track(id, true);
      await api.secret(id, JSON.stringify({ ...form, Pin }));
      try {
        await run("list", { id, path: "." });
      } catch (e) {
        await api.secret(id, "");
        track(id, false);
        throw e;
      }
      // iOS offers to store a password when a filled secure field leaves the
      // screen. Empty it and let that render before the form is dismissed.
      const server = { id, name: form.Name, kind: form.Kind };
      update((old) => ({ ...old, Password: "" }));
      await new Promise((done) => setTimeout(done, 120));
      save(server);
    } catch (e) {
      const message = (e as Error).message;
      if (message.startsWith("SHA256:") && !Pin)
        Alert.alert(
          "Verify server fingerprint",
          form.Host +
            "\n" +
            message +
            "\nCompare with the server administrator before trusting.",
          [
            { text: "Cancel", style: "cancel" },
            {
              text: "Trust and connect",
              onPress: () => attempt(() => submit(message)),
            },
          ],
        );
      else throw e;
    } finally {
      setBusy(false);
    }
  }
  return (
    <ScrollView
      keyboardShouldPersistTaps="handled"
      keyboardDismissMode="interactive"
      automaticallyAdjustKeyboardInsets
    >
      <View style={{ ...row, justifyContent: "space-between" }}>
        <Button
          name="xmark"
          label="Cancel"
          go={async () => {
            update((old) => ({ ...old, Password: "" }));
            await new Promise((done) => setTimeout(done, 120));
            back();
          }}
        />
        <Button
          name="lock.fill"
          label={busy ? "Testing…" : "Connect"}
          go={() => submit()}
        />
      </View>
      <Section>New connection</Section>
      <View style={{ ...row, flexWrap: "wrap" }}>
        {["SFTP", "SMB", "WebDAV", "S3"].map((k) => (
          <Button
            key={k}
            name="server.rack"
            label={k}
            active={form.Kind === k}
            go={() =>
              update({
                ...form,
                Kind: k,
                Host: "",
                Base: "",
                Domain: "",
                Key: "",
                Password: "",
              })
            }
          />
        ))}
      </View>
      {field("Name", "Label")}
      {field(
        "Host",
        form.Kind === "WebDAV"
          ? "https://host/path/"
          : form.Kind === "S3"
            ? "Endpoint host, e.g. s3.amazonaws.com"
            : "Host or host:port",
      )}
      {form.Kind !== "WebDAV" &&
        field(
          "Base",
          form.Kind === "SMB"
            ? "Share name"
            : form.Kind === "S3"
              ? "Bucket or bucket/folder"
              : "Root folder (default /)",
        )}
      {form.Kind === "SMB" && field("Domain", "Domain (optional)")}
      {form.Kind === "S3" && field("Domain", "Region (optional)")}
      {field("User", form.Kind === "S3" ? "Access key ID" : "Username")}
      {form.Kind === "SFTP" && (
        <Button
          name="key.fill"
          label={form.Key ? "Remove selected key" : "Select private key"}
          go={async () => {
            if (form.Key) {
              api.forgetKey();
              update({ ...form, Key: "", Password: "" });
            } else if (await api.present("key", ""))
              update({ ...form, Key: "selected", Password: "" });
          }}
        />
      )}
      {field(
        "Password",
        form.Key
          ? "Key passphrase (if encrypted)"
          : form.Kind === "S3"
            ? "Secret access key"
            : "Password",
        true,
      )}
      <Text style={{ color: c.muted, marginTop: 20, lineHeight: 21 }}>
        Saved in this device’s Keychain.{" "}
        {form.Kind === "SMB"
          ? "SMB requires signing. Traffic may be unencrypted. Use trusted networks or a VPN."
          : form.Kind === "SFTP"
            ? "Verify the server fingerprint on first use."
            : form.Kind === "S3"
              ? "HTTPS only. Use a key limited to one bucket. For S3 compatible storage, tested with MinIO. Objects cannot be renamed or edited in place."
              : "HTTPS only. Redirects are blocked."}
      </Text>
    </ScrollView>
  );
}
function ArchiveView({
  source,
  close,
  done,
}: {
  source: Ref;
  close: () => void;
  done: (p: Place) => void;
}) {
  const c = useColors();
  const [rows, list] = useState<Entry[]>([]),
    [status, message] = useState("Checking archive…"),
    [selected, choose] = useState<Set<string>>(new Set()),
    [busy, setBusy] = useState(false);
  useEffect(() => {
    run<Entry[]>("contents", source)
      .then((a) => {
        list(a);
        message(a.length ? "" : "No files in archive");
      })
      .catch((e) => message(e.message));
  }, [source]);
  const total = rows.reduce(
    (sum, r) => sum + (!selected.size || selected.has(r.Name) ? r.Size : 0),
    0,
  );
  async function extract(name: string) {
    if (busy || !rows.length) return;
    if (total > api.space()) throw Error("Insufficient local storage");
    const path = join(parent(source.path), name);
    setBusy(true);
    try {
      await run("unzip", source, {
        To: path,
        Selected: selected.size ? [...selected] : undefined,
      });
      done({ ...local, path });
    } finally {
      setBusy(false);
    }
  }
  return (
    <SafeAreaView
      style={{ flex: 1, paddingHorizontal: 18, backgroundColor: c.bg }}
    >
      <View style={{ ...row, justifyContent: "space-between" }}>
        {!busy && <Button name="chevron.left" label="Close" go={close} />}
        {busy ? (
          <Text style={{ color: c.accent }}>Extracting…</Text>
        ) : (
          rows.length > 0 && (
            <Button
              name="square.and.arrow.down"
              label={selected.size ? "Extract " + selected.size : "Extract all"}
              go={() =>
                prompt(
                  "New folder",
                  source.entry.Name.slice(0, -4) + " extracted",
                  extract,
                )
              }
            />
          )
        )}
      </View>
      <Section>{source.entry.Name}</Section>
      <Text style={{ color: c.muted }}>
        {status || rows.length + " files · " + bytes(total) + " to extract"}
      </Text>
      <FlatList
        data={rows}
        keyExtractor={(e) => e.Name}
        renderItem={({ item: e }) => (
          <Line
            title={e.Name}
            detail={bytes(e.Size)}
            active={selected.has(e.Name)}
            icon={fileIcon(e)}
            onPress={() => {
              if (!busy)
                choose((old) => {
                  const n = new Set(old);
                  if (n.has(e.Name)) n.delete(e.Name);
                  else n.add(e.Name);
                  return n;
                });
            }}
          />
        )}
      />
    </SafeAreaView>
  );
}

function StorageReport({ rows, close }: { rows: Entry[]; close: () => void }) {
  const c = useColors();
  const [view, setView] = useState("Largest"),
    [groups, group] = useState<Map<string, Entry[]>>(),
    [progress, setProgress] = useState("");
  const stopped = useRef(false);
  useEffect(
    () => () => {
      stopped.current = true;
    },
    [],
  );
  const total = rows.reduce((n, r) => n + r.Size, 0);
  const stats = new Map<string, number>();
  const folder = view === "Folders";
  for (const f of rows) {
    const name = folder
      ? f.Name.includes("/")
        ? f.Name.split("/")[0]
        : "/"
      : f.Name.split("/")
          .pop()!
          .match(/\.([a-z0-9]{1,10})$/i)?.[1]
          ?.toUpperCase() || "Other";
    stats.set(name, (stats.get(name) || 0) + f.Size);
  }
  async function findDuplicates() {
    setView("Duplicates");
    if (groups || progress) return;
    const hashes = new Map<string, Entry[]>();
    const targets = rows.filter(
      (e, i) =>
        e.Size > 0 &&
        (rows[i - 1]?.Size === e.Size || rows[i + 1]?.Size === e.Size),
    );
    try {
      for (const [i, e] of targets.entries()) {
        if (stopped.current) return;
        setProgress("Checking " + (i + 1) + " of " + targets.length);
        const hash = await run<string>("hash", { ...local, path: e.Name });
        const bucket = hashes.get(hash) || [];
        bucket.push(e);
        hashes.set(hash, bucket);
      }
      group(new Map([...hashes].filter(([_, a]) => a.length > 1)));
    } finally {
      setProgress("");
    }
  }
  const entries =
    view === "Duplicates"
      ? [...(groups || new Map<string, Entry[]>())].flatMap(([hash, files]) =>
          files.map((f) => ({ ...f, Mode: hash.slice(0, 10) })),
        )
      : view === "Oldest"
        ? [...rows].sort((a, b) => a.Time - b.Time)
        : rows;
  return (
    <SafeAreaView
      style={{ flex: 1, paddingHorizontal: 18, backgroundColor: c.bg }}
    >
      <View style={{ ...row, justifyContent: "space-between" }}>
        <Button name="chevron.left" label="Done" go={close} />
        <Button
          name="line.3.horizontal.decrease.circle"
          label={view}
          go={() =>
            options("Analyze", {
              Largest: () => setView("Largest"),
              Oldest: () => setView("Oldest"),
              Types: () => setView("Types"),
              Folders: () => setView("Folders"),
              Duplicates: findDuplicates,
            })
          }
        />
      </View>
      <Section>
        {bytes(total)} in {rows.length} {rows.length === 1 ? "file" : "files"}
      </Section>
      <Text style={{ color: c.muted, paddingBottom: 10 }}>
        {progress ||
          (view === "Duplicates"
            ? "Matching SHA-256 values · read-only review"
            : "On My Device, including Trash")}
      </Text>
      {view === "Types" || folder ? (
        <FlatList
          data={[...stats].sort((a, b) => b[1] - a[1])}
          keyExtractor={([name]) => name}
          renderItem={({ item: [name, size] }) => (
            <View style={{ paddingVertical: 10 }}>
              <Text style={{ color: c.text }}>
                {name} · {bytes(size)}
              </Text>
              <View
                style={{
                  marginTop: 8,
                  height: 7,
                  borderRadius: 5,
                  backgroundColor: c.surface,
                }}
              >
                <View
                  style={{
                    height: 7,
                    borderRadius: 5,
                    backgroundColor: c.accent,
                    width: ((100 * size) / Math.max(total, 1) +
                      "%") as `${number}%`,
                  }}
                />
              </View>
            </View>
          )}
        />
      ) : (
        <FlatList
          data={entries}
          keyExtractor={(e) => e.Name}
          ListEmptyComponent={
            <Text style={{ color: c.muted }}>
              {progress ? "" : "No matching files"}
            </Text>
          }
          renderItem={({ item: e }) => (
            <Line
              title={e.Name}
              detail={
                bytes(e.Size) +
                " · " +
                (view === "Duplicates"
                  ? e.Mode
                  : new Date(e.Time).toLocaleDateString())
              }
              icon={fileIcon(e)}
              onPress={() => api.present("preview", e.Name)}
            />
          )}
        />
      )}
    </SafeAreaView>
  );
}

function LibraryScreen() {
  const [archive, inspect] = useState<Ref | null>(null);
  const c = useColors(),
    { width, height } = useWindowDimensions();
  const [lib, change] = useState(initial),
    [locked, lock] = useState(lib.lock),
    [tab, page] = useState(0),
    [dual, split] = useState(false),
    [places, navigate] = useState<Place[]>([local, local]),
    [version, bump] = useState(0),
    [adding, connect] = useState<number | null>(null),
    [sidebar, collapse] = useState(true);
  const [editor, edit] = useState<{
    p: Place;
    name: string;
    body: string;
    origin?: Place & { name: string; sum: string };
  } | null>(null);
  const [differences, showDifferences] = useState<ReturnType<
    typeof compare
  > | null>(null);
  async function comparePanes() {
    const [a, b] = await Promise.all(
      places.map((p) => run<Entry[]>("list", p)),
    );
    showDifferences(compare(a, b));
  }
  const [report, analyze] = useState<Entry[] | null>(null);
  const [held, hold] = useState(false);
  const [progress, meter] = useState({ n: 0, speed: 0 });
  const running = useRef(""),
    started = useRef(0);
  const wide = width >= 768;
  const patch = (value: Partial<Library>) =>
    change((old) => ({ ...old, ...value }));
  const refresh = () => bump((n) => n + 1);
  const label = (p: Place) =>
    p.id === "local"
      ? "On My Device"
      : lib.servers.find((s) => s.id === p.id)?.name || "Unavailable";
  function go(i: number, p: Place) {
    navigate((a) =>
      a.map((v, j) => (j === i ? { id: p.id, path: p.path } : v)),
    );
    page(1);
  }
  const remember = (f: Ref) =>
    patch({
      recent: [f, ...lib.recent.filter((r) => !same(f, r))].slice(0, 25),
    });
  function favorite(f: Ref) {
    const other = lib.favorites.filter((r) => !same(f, r));
    patch({
      favorites: other.length === lib.favorites.length ? [f, ...other] : other,
    });
  }
  useEffect(() => {
    attempt(() => api.save(JSON.stringify(lib)));
  }, [lib]);
  function track(id: string, pending: boolean) {
    change((old) => ({
      ...old,
      pending: pending
        ? [...old.pending, id]
        : old.pending.filter((v) => v !== id),
    }));
  }
  useEffect(() => {
    // Temporary files left by a copy that was cut off, for example when the
    // app was closed, are moved to Trash before any job starts.
    run<number>("sweep", local)
      .then((n) => n && refresh())
      .catch(() => {});
  }, []);
  useEffect(() => {
    // Remove Keychain records orphaned by a crash during connection setup.
    const orphans = lib.pending.filter(
      (id) => !lib.servers.some((s) => s.id === id),
    );
    attempt(async () => {
      for (const id of orphans) await api.secret(id, "");
      if (lib.pending.length) patch({ pending: [] });
    });
  }, []);
  useEffect(() => {
    const receive = () =>
      attempt(async () => {
        if (!locked && (await api.receiveShared())) refresh();
      });
    receive();
    api.protect(lib.lock);
    const sub = AppState.addEventListener("change", (s) => {
      if (s === "active") {
        receive();
        if (locked) unlock();
      }
      if (s === "background" && lib.lock) lock(true);
    });
    return () => sub.remove();
  }, [lib.lock, locked]);
  const asking = useRef(false);
  // A device without a passcode cannot verify anyone, so it must not keep
  // the library locked forever.
  async function unlock() {
    if (asking.current) return;
    asking.current = true;
    try {
      if ((await api.authenticate()) !== "failed") lock(false);
    } finally {
      asking.current = false;
    }
  }
  useEffect(() => {
    if (locked && AppState.currentState === "active") attempt(unlock);
  }, []);
  function status(id: string, value: string) {
    change((old) => ({
      ...old,
      jobs: old.jobs.map((j) => (j.id === id ? { ...j, status: value } : j)),
    }));
  }
  useEffect(() => {
    if (locked || lib.paused || running.current) return;
    const j = lib.jobs.find((j) => j.status === "Queued");
    if (!j) return;
    running.current = j.id;
    hold(false);
    started.current = Date.now();
    status(j.id, "Copying");
    meter({ n: 0, speed: 0 });
    const timer = setInterval(() => {
      const n = api.progress(j.id);
      meter({
        n,
        speed: (1000 * n) / Math.max(1, Date.now() - started.current),
      });
    }, 450);
    async function perform(job: Job) {
      if (job.dst.id === "local" && job.src.entry.Size > api.space())
        throw Error("Insufficient local space");
      await run(job.recover ? "recover" : "copy", job.src, {
        Ticket: job.ticket,
        ID: job.id,
        Dest: job.dst.id,
        To: job.dst.path,
        Size: job.src.entry.Size,
      });
    }
    perform(j)
      .then(() => {
        change((old) => ({
          ...old,
          jobs: old.jobs.map((v) =>
            v.id === j.id ? { ...v, status: "Verified" } : v,
          ),
          backedUp: j.asset
            ? {
                ...old.backedUp,
                [j.dst.id]: {
                  ...old.backedUp[j.dst.id],
                  [j.asset]: j.dst.path,
                },
              }
            : old.backedUp,
        }));
        refresh();
      })
      .catch((e) => status(j.id, e.message + " • inspect destination"))
      .finally(() => {
        clearInterval(timer);
        running.current = "";
        refresh();
      });
  }, [lib.jobs, lib.paused, locked, version]);
  function transferMenu(job: Job) {
    if (job.status === "Queued") {
      status(job.id, "Cancelled");
      return;
    }
    if (job.status === "Verified") {
      go(0, { ...job.dst, path: parent(job.dst.path) });
      return;
    }
    if (job.status === "Copying") {
      const actions: Record<string, () => unknown> = {};
      if (!job.recover && (held || progress.n < job.src.entry.Size)) {
        actions[held ? "Resume copy" : "Pause copy"] = () => {
          if (api.pause(job.id, !held)) hold(!held);
        };
      }
      actions["Cancel transfer"] = () => api.cancel(job.id);
      options(
        "Keep port21 open. A server can disconnect during pause.",
        actions,
      );
      return;
    }
    const actions: Record<string, () => unknown> = {
      "Retry with new copy": () =>
        queue([job.src], { ...job.dst, path: parent(job.dst.path) }),
    };
    if (job.ticket) {
      actions["Verify and finish staged upload"] = () =>
        change((old) => ({
          ...old,
          jobs: old.jobs.map((j) =>
            j.id === job.id ? { ...j, recover: true, status: "Queued" } : j,
          ),
        }));
      actions["Copy staged filename"] = () =>
        api.clipboard(".port21-" + job.ticket + ".partial");
    }
    options(job.status, actions);
  }
  const stageTicket = (to: Place) =>
    lib.servers.some(
      (s) => s.id === to.id && ["WebDAV", "SFTP", "SMB"].includes(s.kind),
    )
      ? api.ticket()
      : undefined;
  // Copies a folder tree into a new folder. Existing folders are never merged.
  async function queueFolder(f: Ref, to: Place) {
    if (isFolder(to))
      throw Error("Read-only location. Use Export to Files on a local file.");
    if (to.id === f.id && (to.path + "/").startsWith(f.path + "/"))
      throw Error("Choose a destination outside this folder.");
    const names = (await run<Entry[]>("list", to)).map((r) => r.Name);
    const name = unique(f.entry.Name, names);
    const root = join(to.path, name);
    const plan = planFolderCopy(await run<Entry[]>("tree", f), f, root);
    if (to.id === "local" && plan.size > api.space())
      throw Error("Insufficient local space");
    const confirmed = await new Promise<boolean>((resolve) =>
      Alert.alert(
        "Copy folder to " + label(to) + "?",
        plan.files.length +
          " files · " +
          bytes(plan.size) +
          (name === f.entry.Name
            ? ""
            : "\nA folder with this name exists. The copy is created as " +
              name +
              "."),
        [
          { text: "Cancel", style: "cancel", onPress: () => resolve(false) },
          { text: "Copy", onPress: () => resolve(true) },
        ],
      ),
    );
    if (!confirmed) return;
    await run("mkdirs", to, { Selected: plan.folders });
    const jobs: Job[] = plan.files.map((file) => ({
      id: uid(),
      ticket: stageTicket(to),
      src: file.src,
      dst: { id: to.id, path: file.path },
      status: "Queued",
    }));
    change((old) => ({ ...old, jobs: [...old.jobs, ...jobs] }));
    refresh();
    page(2);
  }
  async function queue(files: Ref[], to: Place, assets?: Map<string, string>) {
    if (!files.length) return;
    if (isFolder(to))
      throw Error("Read-only location. Use Export to Files on a local file.");
    const names = (await run<Entry[]>("list", to)).map((r) => r.Name);
    const add = (f: Ref, name: string) => {
      const path = join(to.path, name);
      const job: Job = {
        id: uid(),
        ticket: stageTicket(to),
        asset: assets?.get(f.entry.Name) || undefined,
        src: f,
        dst: { ...to, path },
        status: "Queued",
      };
      change((old) => ({ ...old, jobs: [...old.jobs, job] }));
    };
    for (const f of files) {
      const next = unique(f.entry.Name, names);
      if (next !== f.entry.Name) {
        const chosen = await new Promise<string | undefined>((resolve) =>
          Alert.alert("Name already in use", f.entry.Name, [
            { text: "Skip", onPress: () => resolve(undefined) },
            { text: "Keep both", onPress: () => resolve(next) },
            {
              text: "Rename",
              onPress: () =>
                Alert.prompt(
                  "Save as",
                  "",
                  [
                    { text: "Skip", onPress: () => resolve(undefined) },
                    { text: "Save", onPress: (t) => resolve(t) },
                  ],
                  "plain-text",
                  next,
                ),
            },
          ]),
        );
        if (chosen) {
          add(f, chosen);
          names.push(chosen);
        }
      } else {
        add(f, next);
        names.push(next);
      }
    }
    page(2);
  }
  async function open(f: Ref) {
    if (f.entry.Dir) return go(0, f);
    remember(f);
    if (f.id === "local" && /\.zip$/i.test(f.entry.Name)) return inspect(f);
    if (f.id === "local") await api.present("preview", f.path);
    else
      Alert.alert(f.entry.Name, "Copy to On My Device for offline viewing?", [
        { text: "Cancel" },
        { text: "Download", onPress: () => attempt(() => queue([f], local)) },
      ]);
  }
  function actions(f: Ref, i: number, anchor?: number) {
    const e = f.entry,
      p = { id: f.id, path: parent(f.path) },
      here = f.id === "local",
      other = places[1 - i];
    const a: Record<string, () => unknown> = {};
    a[
      lib.favorites.some((v) => same(v, f)) ? "Remove favorite" : "Add favorite"
    ] = () => favorite(f);
    if (e.Dir && !f.path.startsWith(".Trash")) {
      if (dual) a["Copy folder to other pane"] = () => queueFolder(f, other);
      if (!here) a["Download folder offline"] = () => queueFolder(f, local);
    }
    if (!e.Dir) {
      if (dual) a["Copy to other pane"] = () => queue([f], other);
      if (!here) a["Download offline"] = () => queue([f], local);
      if (!isFolder(f)) a.Duplicate = () => queue([f], p);
      a["Edit as text"] = async () => {
        const doc = await run<{ Text: string; Sum: string }>("edit", f);
        edit({
          p: isFolder(f) ? local : p,
          body: doc.Text,
          name: unique(e.Name, [e.Name]),
          origin: fixed(f)
            ? undefined
            : { id: f.id, path: f.path, name: e.Name, sum: doc.Sum },
        });
      };
      a["SHA-256"] = async () => {
        const sum = await run<string>("hash", f);
        Alert.alert("SHA-256", sum, [
          { text: "OK" },
          { text: "Copy", onPress: () => api.clipboard(sum) },
        ]);
      };
      if (here) a["Export to Files"] = () => api.present("export", f.path);
      if (here) a.Share = () => api.present("share", f.path);
    }
    if (here) {
      const move = async (dst: string) => {
        await api.move(f.path, dst);
        follow(f, dst.startsWith(".Trash/") ? null : dst);
        refresh();
      };
      a.Rename = () => prompt("Rename", e.Name, (n) => move(join(p.path, n)));
      if (dual && other.id === "local")
        a["Move to other pane"] = () => move(join(other.path, e.Name));
      a["Create ZIP"] = async () => {
        await run("zip", f, { To: f.path + ".zip" });
        refresh();
      };
      if (/\.zip$/i.test(e.Name)) a["View and extract ZIP"] = () => inspect(f);
      if (f.path.startsWith(".Trash/"))
        a["Restore to device root"] = () =>
          prompt("Restore as", e.Name.replace(/^[^-]+-/, ""), (n) =>
            move(join(".", n)),
          );
      else if (f.path !== ".Trash")
        a["Move to Trash"] = () =>
          Alert.alert("Move to Trash?", e.Name, [
            { text: "Cancel" },
            {
              text: "Move",
              style: "destructive",
              onPress: () =>
                attempt(() => move(".Trash/" + uid() + "-" + e.Name)),
            },
          ]);
    }
    if (!here && !fixed(f))
      a.Rename = () =>
        prompt("Rename", e.Name, async (n) => {
          const to = join(p.path, n);
          await run("rename", f, { To: to });
          follow(f, to);
          refresh();
        });
    a["Copy relative path"] = () => api.clipboard(f.path);
    a.Properties = () =>
      Alert.alert(
        e.Name,
        [
          label(f),
          f.path,
          bytes(e.Size),
          e.Mode,
          e.Time ? new Date(e.Time).toLocaleString() : "",
        ].join("\n"),
      );
    options(e.Name, a, anchor);
  }
  function follow(f: Place, to: string | null) {
    change((old) => ({
      ...old,
      favorites: retarget(old.favorites, f.id, f.path, to),
      recent: retarget(old.recent, f.id, f.path, to),
    }));
  }
  function saveInPlace() {
    const draft = editor,
      origin = editor?.origin;
    if (!draft || !origin) return;
    const backup = backupName(origin.name, new Date());
    Alert.alert(
      "Save changes to " + origin.name + "?",
      "The previous version is kept as " + backup + ".",
      [
        { text: "Cancel", style: "cancel" },
        {
          text: "Save with backup",
          onPress: () =>
            attempt(async () => {
              const sum = await run<string>("save", origin, {
                Text: draft.body,
                Expect: origin.sum,
                Ticket: api.ticket(),
                To: join(parent(origin.path), backup),
              });
              edit((now) =>
                now && now.origin?.path === origin.path
                  ? { ...now, origin: { ...origin, sum } }
                  : now,
              );
              refresh();
            }),
        },
      ],
    );
  }
  // Read-only folders and object stores cannot rename or replace entries.
  function fixed(p: Place) {
    return lib.servers.some(
      (s) => s.id === p.id && ["Folder", "S3"].includes(s.kind),
    );
  }
  function isFolder(p: Place) {
    return lib.servers.some((s) => s.id === p.id && s.kind === "Folder");
  }
  async function selectFolder(i: number) {
    const id = api.ticket();
    track(id, true);
    const result = await api.present("folder", id);
    const name = Array.isArray(result) ? result[0] : undefined;
    if (typeof name === "string" && name) {
      const server = { id, name, kind: "Folder" };
      change((old) => ({
        ...old,
        servers: [...old.servers, server],
        pending: old.pending.filter((v) => v !== id),
      }));
      go(i, { id, path: "." });
    } else track(id, false);
  }
  function locations(i: number) {
    const opts: Record<string, () => unknown> = {
      "On My Device": () => go(i, local),
    };
    lib.servers.forEach(
      (s, n) =>
        (opts[n + 1 + ". " + s.name] = () => go(i, { id: s.id, path: "." })),
    );
    opts["Choose folder in Files"] = () => selectFolder(i);
    opts["Connect server"] = () => connect(i);
    options("Locations", opts);
  }
  function add(p: Place) {
    if (isFolder(p))
      return Alert.alert(
        "Read-only location",
        "To write a copy here, select Export to Files on a local file.",
      );
    options("Create in " + label(p), {
      ...(p.id !== "local"
        ? {
            "Back up selected photos here": () =>
              Alert.alert(
                "Copy selected media?",
                "Items already verified on this connection are skipped. Keeps local imports as well as verified server copies. Nothing is removed from your photo library. Live Photo pairs and metadata are not guaranteed.",
                [
                  { text: "Cancel" },
                  {
                    text: "Choose",
                    onPress: () => attempt(() => pick("photos", p)),
                  },
                ],
              ),
          }
        : {}),
      "New folder": () =>
        prompt("Folder name", "", async (n) => {
          await run("mkdir", { ...p, path: join(p.path, n) });
          refresh();
        }),
      "New text file": () => edit({ p, name: "Untitled.txt", body: "" }),
    });
  }
  async function pick(action: string, destination?: Place) {
    try {
      // For a backup, assets already verified on this connection are skipped.
      const known =
        action === "photos" && destination
          ? JSON.stringify(Object.keys(lib.backedUp[destination.id] || {}))
          : "";
      const n = await api.present(action, known);
      if (!Array.isArray(n)) {
        if (n) go(0, local);
        return;
      }
      const picked = n.map((v) =>
        typeof v === "string" ? { Name: v, Asset: "" } : v,
      );
      const fresh = picked.filter((v) => v.Name);
      const skipped = picked.length - fresh.length;
      if (destination && fresh.length) {
        const selected = new Map(fresh.map((v) => [v.Name, v.Asset]));
        const rows = await run<Entry[]>("list", local);
        await queue(
          rows.filter((r) => selected.has(r.Name)).map((r) => locate(local, r)),
          destination,
          selected,
        );
      } else if (fresh.length) go(0, local);
      if (skipped)
        Alert.alert(
          "Already backed up",
          skipped +
            (skipped === 1 ? " item was" : " items were") +
            " skipped because a verified copy was recorded on " +
            label(destination || local) +
            ".",
        );
    } finally {
      refresh();
    }
  }
  const header = (name: string) => (
    <Text
      style={{
        color: c.text,
        fontSize: 33,
        fontWeight: "800",
        letterSpacing: -1,
      }}
    >
      {name}
    </Text>
  );
  const hint = { color: c.muted, fontSize: 14, lineHeight: 20 };
  const refs = (a: Ref[]) =>
    a.map((f) => (
      <Line
        key={f.id + ":" + f.path}
        icon={fileIcon(f.entry)}
        title={f.entry.Name}
        detail={label(f) + " · " + f.path}
        onPress={() => open(f)}
        more={(anchor) => actions(f, 0, anchor)}
      />
    ));
  const count = lib.jobs.filter((j) =>
    ["Queued", "Copying"].includes(j.status),
  ).length;
  const nav = (
    <View
      style={{
        flexDirection: wide ? "column" : "row",
        justifyContent: wide ? "flex-start" : "space-around",
        gap: wide ? 12 : 0,
        padding: wide ? 12 : 4,
        borderColor: c.line,
        borderTopWidth: wide ? 0 : 0.5,
        backgroundColor: c.surface,
        width: wide ? 196 : undefined,
      }}
    >
      {wide && <Section>port21</Section>}
      {tabs.map((name, i) => (
        <Pressable
          key={name}
          accessibilityRole="tab"
          accessibilityLabel={name}
          testID={"tab-" + name}
          accessibilityState={{ selected: i === tab }}
          style={{
            flexDirection: wide ? "row" : "column",
            minHeight: 48,
            flex: wide ? undefined : 1,
            alignItems: "center",
            justifyContent: wide ? "flex-start" : "center",
            gap: wide ? 12 : 4,
          }}
          onPress={() => {
            api.tap();
            page(i);
          }}
        >
          <SymbolView
            name={icons[i]}
            size={22}
            tintColor={tab === i ? c.accent : c.muted}
          />
          <Text
            style={{
              color: tab === i ? c.accent : c.muted,
              fontSize: wide ? 16 : 11,
              fontWeight: "600",
            }}
          >
            {name}
          </Text>
        </Pressable>
      ))}
    </View>
  );
  const frame = { flex: 1, backgroundColor: c.bg };
  if (locked)
    return (
      <SafeAreaView
        style={[frame, { alignItems: "center", justifyContent: "center" }]}
      >
        {header("port21")}
        <Button name="lock.fill" label="Unlock library" go={unlock} />
      </SafeAreaView>
    );
  if (adding !== null)
    return (
      <SafeAreaView style={[frame, { paddingHorizontal: 20 }]}>
        <Connect
          back={() => connect(null)}
          track={track}
          save={(s) => {
            change((old) => ({
              ...old,
              servers: [...old.servers, s],
              pending: old.pending.filter((v) => v !== s.id),
            }));
            go(adding, { id: s.id, path: "." });
            connect(null);
          }}
        />
      </SafeAreaView>
    );
  if (editor)
    return (
      <SafeAreaView style={frame}>
        <KeyboardAvoidingView
          behavior="padding"
          style={{ flex: 1, paddingHorizontal: 16 }}
        >
          <View style={{ ...row, justifyContent: "space-between" }}>
            <Button
              name="xmark"
              label="Close"
              go={() =>
                Alert.alert("Discard draft?", undefined, [
                  { text: "Keep editing" },
                  {
                    text: "Discard",
                    style: "destructive",
                    onPress: () => edit(null),
                  },
                ])
              }
            />
            <Button
              name="curlybraces"
              small
              label="Format JSON"
              go={() =>
                edit({
                  ...editor,
                  body: JSON.stringify(JSON.parse(editor.body), null, 2),
                })
              }
            />
            {editor.origin && (
              <Button name="checkmark" label="Save" go={saveInPlace} />
            )}
            <Button
              name="doc.badge.plus"
              small={!!editor.origin}
              label="Save as"
              go={() =>
                prompt("Save a new file", editor.name, async (n) => {
                  await run(
                    "write",
                    { ...editor.p, path: join(editor.p.path, n) },
                    { Text: editor.body },
                  );
                  edit(null);
                  refresh();
                })
              }
            />
          </View>
          <Text style={hint}>
            {editor.origin
              ? label(editor.origin) +
                " / " +
                editor.origin.path +
                " · Save keeps the previous version as a backup"
              : label(editor.p) + " / " + editor.name}
          </Text>
          <TextInput
            multiline
            testID="editor-body"
            accessibilityLabel="File contents"
            autoCapitalize="none"
            autoCorrect={false}
            style={{
              flex: 1,
              fontFamily: "Menlo",
              color: c.text,
              fontSize: 15,
              textAlignVertical: "top",
            }}
            value={editor.body}
            onChangeText={(body) => edit({ ...editor, body })}
          />
        </KeyboardAvoidingView>
      </SafeAreaView>
    );
  if (differences)
    return (
      <SafeAreaView style={[frame, { paddingHorizontal: 18 }]}>
        <Button
          name="chevron.left"
          label="Done"
          go={() => showDifferences(null)}
        />
        {header("Compare folders")}
        <Text style={hint}>
          Names, sizes and dates only. Includes hidden files. Subfolders and
          file contents are not compared.
        </Text>
        <FlatList
          data={differences}
          keyExtractor={(d) => d.name}
          ListEmptyComponent={<Section>No metadata differences</Section>}
          renderItem={({ item }) => (
            <View
              style={{
                paddingVertical: 12,
                borderBottomWidth: 0.5,
                borderColor: c.line,
              }}
            >
              <Text style={{ color: c.text, fontSize: 17 }}>{item.name}</Text>
              <Text style={hint}>{item.reason}</Text>
            </View>
          )}
        />
      </SafeAreaView>
    );
  if (archive)
    return (
      <ArchiveView
        source={archive}
        close={() => inspect(null)}
        done={(p) => {
          inspect(null);
          go(0, p);
          refresh();
        }}
      />
    );
  if (report)
    return <StorageReport rows={report} close={() => analyze(null)} />;
  const toggle = (key: "showRecent" | "compact" | "hidden", title: string) => (
    <Line
      title={title}
      icon={lib[key] ? "checkmark.circle.fill" : "circle"}
      onPress={() => patch({ [key]: !lib[key] })}
    />
  );
  return (
    <SafeAreaView style={[frame, { flexDirection: wide ? "row" : "column" }]}>
      <StatusBar style="auto" />
      {wide && sidebar && nav}
      <View style={{ flex: 1 }}>
        <View style={{ ...row, paddingHorizontal: 18, paddingVertical: 6 }}>
          {wide && (
            <Button
              small
              name="sidebar.left"
              label="Sidebar"
              go={() => collapse(!sidebar)}
            />
          )}
          <View style={{ flex: 1 }}>
            {header(tab === 0 ? "port21" : tabs[tab])}
          </View>
          {tab === 0 && (
            <Button
              name="plus.circle.fill"
              label="Connect"
              go={() => connect(0)}
            />
          )}
          {tab === 1 && dual && (
            <Button
              small
              name="equal.square"
              label="Compare folders"
              go={comparePanes}
            />
          )}
          {tab === 1 && (
            <Button
              name="rectangle.split.2x1"
              label={dual ? "Single" : "Dual"}
              go={() => split(!dual)}
            />
          )}
        </View>
        {tab === 1 ? (
          <View
            style={{
              flex: 1,
              flexDirection: width > height || wide ? "row" : "column",
            }}
          >
            {places.slice(0, dual ? 2 : 1).map((p, i) => (
              <View
                key={i}
                style={{
                  flex: 1,
                  borderWidth: dual ? 0.5 : 0,
                  borderColor: c.line,
                }}
              >
                <Pane
                  p={p}
                  set={(v) => go(i, v)}
                  lib={lib}
                  version={version}
                  label={label(p)}
                  open={open}
                  actions={(f, a) => actions(f, i, a)}
                  locations={() => locations(i)}
                  add={() => add(p)}
                  send={
                    dual
                      ? (fs) => attempt(() => queue(fs, places[1 - i]))
                      : undefined
                  }
                />
              </View>
            ))}
          </View>
        ) : (
          <ScrollView
            contentContainerStyle={{ paddingHorizontal: 20, paddingBottom: 32 }}
          >
            {tab === 0 && (
              <>
                <Text style={hint}>
                  Your files. Your servers. Your control.
                </Text>
                <View
                  style={{
                    ...row,
                    justifyContent: "space-around",
                    marginVertical: 20,
                    backgroundColor: c.surface,
                    borderRadius: 16,
                    padding: 10,
                    flexWrap: "wrap",
                  }}
                >
                  <Button
                    name="square.and.arrow.down"
                    label="Import"
                    go={() => pick("files")}
                  />
                  <Button
                    name="photo"
                    label="Photos"
                    go={() => pick("photos")}
                  />
                  <Button
                    name="folder.badge.plus"
                    label="New"
                    go={() => {
                      go(0, local);
                      add(local);
                    }}
                  />
                </View>
                <Line
                  icon="internaldrive.fill"
                  title="On My Device"
                  detail={
                    bytes(api.space()) +
                    " available · includes offline downloads"
                  }
                  onPress={() => go(0, local)}
                />
                {!!count && (
                  <Line
                    icon="arrow.up.arrow.down"
                    title={count + " transfers active"}
                    onPress={() => page(2)}
                  />
                )}
                <Section>Locations</Section>
                <Line
                  icon="folder.badge.plus"
                  title="Choose folder in Files"
                  detail="Browse a folder on a drive or file provider"
                  onPress={() => selectFolder(0)}
                />
                {lib.servers.map((s) => (
                  <Line
                    key={s.id}
                    icon={s.kind === "Folder" ? "folder.fill" : "server.rack"}
                    title={s.name}
                    detail={s.kind === "Folder" ? "Files · read-only" : s.kind}
                    onPress={() => go(0, { id: s.id, path: "." })}
                    more={() =>
                      Alert.alert(
                        "Remove connection?",
                        s.name +
                          " and its Keychain entry will be removed. Remote files stay in place.",
                        [
                          { text: "Cancel" },
                          {
                            text: "Remove",
                            style: "destructive",
                            onPress: () =>
                              attempt(async () => {
                                await api.secret(s.id, "");
                                change((l) => ({
                                  ...l,
                                  servers: l.servers.filter(
                                    (v) => v.id !== s.id,
                                  ),
                                  favorites: l.favorites.filter(
                                    (v) => v.id !== s.id,
                                  ),
                                  recent: l.recent.filter((v) => v.id !== s.id),
                                  backedUp: Object.fromEntries(
                                    Object.entries(l.backedUp).filter(
                                      ([id]) => id !== s.id,
                                    ),
                                  ),
                                  jobs: l.jobs.filter(
                                    (j) =>
                                      j.src.id !== s.id && j.dst.id !== s.id,
                                  ),
                                }));
                                navigate((a) =>
                                  a.map((p) => (p.id === s.id ? local : p)),
                                );
                              }),
                          },
                        ],
                      )
                    }
                  />
                ))}
                {!lib.servers.length && (
                  <Line
                    icon="network"
                    title="Connect a server"
                    detail="SFTP, SMB, HTTPS WebDAV or S3"
                    onPress={() => connect(0)}
                  />
                )}
                {!!lib.favorites.length && (
                  <>
                    <Section>Favorites</Section>
                    {refs(lib.favorites.slice(0, 4))}
                  </>
                )}
                {lib.showRecent && (
                  <>
                    <Section>Recent</Section>
                    {lib.recent.length ? (
                      refs(lib.recent.slice(0, 8))
                    ) : (
                      <Text style={hint}>Files you open appear here.</Text>
                    )}
                  </>
                )}
              </>
            )}
            {tab === 2 && (
              <>
                <Text style={hint}>
                  Keep port21 open. Copies run one at a time and verify by
                  reading back the destination. Server uploads are staged and
                  verified before publishing. An interruption can leave partial
                  files.
                </Text>
                <Button
                  name={lib.paused ? "play.fill" : "pause.fill"}
                  label={
                    lib.paused ? "Resume queue" : "Pause after current file"
                  }
                  go={() => patch({ paused: !lib.paused })}
                />
                {lib.jobs.length === 0 && <Section>No transfers yet</Section>}
                {lib.jobs.length > 200 && (
                  <Text style={hint}>
                    Showing the latest 200 of {lib.jobs.length} transfers.
                  </Text>
                )}
                {lib.jobs
                  .filter((j) => ["Queued", "Copying"].includes(j.status))
                  .slice(0, 1)
                  .concat([...lib.jobs].reverse().slice(0, 200))
                  .filter((j, i, a) => a.findIndex((v) => v.id === j.id) === i)
                  .map((j) => {
                    const active = j.status === "Copying",
                      queued = j.status === "Queued";
                    return (
                      <Line
                        key={j.id}
                        icon={
                          j.status === "Verified"
                            ? "checkmark.circle.fill"
                            : active
                              ? "arrow.up.arrow.down"
                              : "clock"
                        }
                        title={j.src.entry.Name + " → " + label(j.dst)}
                        detail={
                          active
                            ? j.recover
                              ? "Checking staged upload…"
                              : held
                                ? "Paused · " + bytes(progress.n)
                                : progress.n >= j.src.entry.Size
                                  ? "Verifying…"
                                  : Math.floor(
                                      (100 * progress.n) / j.src.entry.Size,
                                    ) +
                                    "% · " +
                                    bytes(progress.n) +
                                    " · " +
                                    bytes(progress.speed) +
                                    "/s" +
                                    (progress.speed > 0
                                      ? " · " +
                                        Math.ceil(
                                          (j.src.entry.Size - progress.n) /
                                            progress.speed,
                                        ) +
                                        "s left"
                                      : "")
                            : j.status
                        }
                        onPress={() => {
                          transferMenu(j);
                        }}
                      />
                    );
                  })}
                <Text style={hint}>
                  Tap active work for controls, a failure for recovery, or a
                  verified copy to reveal its folder.
                </Text>
                {!!lib.jobs.length && (
                  <Button
                    name="trash"
                    label="Clear finished history"
                    go={() =>
                      patch({
                        jobs: lib.jobs.filter((j) =>
                          ["Queued", "Copying"].includes(j.status),
                        ),
                      })
                    }
                  />
                )}
              </>
            )}
            {tab === 3 &&
              (lib.favorites.length ? (
                refs(lib.favorites)
              ) : (
                <Text style={hint}>
                  Use the actions menu beside a file or folder to favorite it.
                </Text>
              ))}
            {tab === 4 && (
              <>
                <Section>Library</Section>
                {toggle("hidden", "Show hidden files")}
                {toggle("compact", "Compact rows")}
                {toggle("showRecent", "Show recent files on Home")}
                <Line
                  icon="clock"
                  title="Clear recent files list"
                  onPress={() => patch({ recent: [] })}
                />
                <Line
                  icon="chart.bar.fill"
                  title="Analyze device files"
                  onPress={async () =>
                    analyze(
                      (await run<Entry[]>("scan", local)).sort(
                        (a, b) => b.Size - a.Size,
                      ),
                    )
                  }
                />
                <Line
                  icon="trash"
                  title="Trash"
                  detail="Restore items from their actions menu"
                  onPress={async () => {
                    try {
                      await run("mkdir", { ...local, path: ".Trash" });
                    } catch {}
                    go(0, { ...local, path: ".Trash" });
                  }}
                />
                <Line
                  icon="photo.on.rectangle"
                  title="Forget photo backup history"
                  detail={
                    Object.values(lib.backedUp).reduce(
                      (n, v) => n + Object.keys(v).length,
                      0,
                    ) + " items recorded · server files stay in place"
                  }
                  onPress={() =>
                    Alert.alert(
                      "Forget photo backup history?",
                      "Later backups will offer every selected item again. No files are removed.",
                      [
                        { text: "Cancel", style: "cancel" },
                        {
                          text: "Forget",
                          style: "destructive",
                          onPress: () => patch({ backedUp: {} }),
                        },
                      ],
                    )
                  }
                />
                <Section>Privacy</Section>
                <Line
                  icon={lib.lock ? "lock.fill" : "lock.open"}
                  title={"App lock · " + (lib.lock ? "On" : "Off")}
                  detail="Biometrics or device passcode. Files shared with Apple Files remain accessible there."
                  onPress={async () => {
                    const result = await api.authenticate();
                    if (result === "ok") patch({ lock: !lib.lock });
                    else if (result === "unavailable")
                      lib.lock
                        ? patch({ lock: false })
                        : Alert.alert(
                            "Set a device passcode first",
                            "App lock uses Face ID, Touch ID or the device passcode.",
                          );
                  }}
                />
                <Section>port21</Section>
                {(
                  [
                    ["hand.raised.fill", "Privacy policy", "PRIVACY.md"],
                    ["questionmark.circle", "Help and support", "SUPPORT.md"],
                    ["doc.text", "Licenses", "THIRD_PARTY_NOTICES.md"],
                  ] as const
                ).map(([icon, title, file]) => (
                  <Line
                    key={file}
                    icon={icon}
                    title={title}
                    detail="Opens github.com in your browser"
                    onPress={() => Linking.openURL(pages + file)}
                  />
                ))}
                <Text style={hint}>
                  {config.expo.version} · No ads or tracking. Direct connections only. Local
                  files are visible in Files. Use Dual in Browse to copy between
                  locations.
                </Text>
              </>
            )}
          </ScrollView>
        )}
      </View>
      {!wide && nav}
    </SafeAreaView>
  );
}
export default function App() {
  return (
    <SafeAreaProvider>
      <Theme.Provider value={appearance(useColorScheme() === "dark")}>
        <LibraryScreen />
      </Theme.Provider>
    </SafeAreaProvider>
  );
}
