export type Entry = {
  Name: string;
  Size: number;
  Dir: boolean;
  Mode: string;
  Time: number;
};
export type Place = { id: string; path: string };
export type Ref = Place & { entry: Entry };
export const local: Place = { id: "local", path: "." };
export function join(p: string, n: string) {
  if (!n.trim() || n === "." || n === ".." || /[\/\\\x00-\x1f]/.test(n))
    throw Error("Choose a single valid name.");
  return p === "." ? n : p + "/" + n;
}
export function unique(n: string, names: string[]) {
  const ext = n.lastIndexOf(".") > 0 ? n.slice(n.lastIndexOf(".")) : "";
  const base = n.slice(0, n.length - ext.length);
  const used = new Set(names.map((n) => n.normalize().toLowerCase()));
  let next = n,
    i = 2;
  while (used.has(next.normalize().toLowerCase()))
    next = base + " " + i++ + ext;
  return next;
}
export function sorted(
  rows: Entry[],
  search: string,
  hidden: boolean,
  sort: string,
  desc: boolean,
) {
  return rows
    .filter(
      (r) =>
        (hidden || !r.Name.startsWith(".")) &&
        r.Name.toLowerCase().includes(search.toLowerCase()),
    )
    .sort(
      (a, b) =>
        Number(b.Dir) - Number(a.Dir) ||
        (desc ? -1 : 1) *
          (sort === "Size"
            ? a.Size - b.Size
            : sort === "Date"
              ? a.Time - b.Time
              : sort === "Type"
                ? a.Name.split(".")
                    .pop()!
                    .localeCompare(b.Name.split(".").pop()!)
                : a.Name.localeCompare(b.Name)),
    );
}
export function bytes(n: number) {
  const i = Math.min(
    5,
    Math.max(0, Math.floor(Math.log(Math.max(n, 1)) / Math.log(1024))),
  );
  return (
    (n / 1024 ** i).toFixed(i ? 1 : 0) +
    " " +
    ["B", "KB", "MB", "GB", "TB", "PB"][i]
  );
}

// Metadata differences are candidates for review, never an instruction to sync.
export function compare(left: Entry[], right: Entry[]) {
  const a = new Map(left.map((v) => [v.Name, v])),
    b = new Map(right.map((v) => [v.Name, v]));
  return [...new Set([...a.keys(), ...b.keys()])].flatMap((name) => {
    const x = a.get(name),
      y = b.get(name);
    const reason = !x
      ? "Second only"
      : !y
        ? "First only"
        : x.Dir !== y.Dir
          ? "Different kinds"
          : x.Dir
            ? ""
            : x.Size !== y.Size
              ? "Different sizes"
              : x.Time !== y.Time
                ? "Different dates"
                : "";
    return reason ? [{ name, reason }] : [];
  });
}

// Timestamped sibling name for the version an in-place save preserves.
export function backupName(name: string, at: Date) {
  const dot = name.lastIndexOf(".");
  const ext = dot > 0 ? name.slice(dot) : "";
  const stamp = at
    .toISOString()
    .slice(0, 19)
    .replace(/[-:]/g, "")
    .replace("T", "-");
  return name.slice(0, name.length - ext.length) + ".backup-" + stamp + ext;
}

// Keeps saved references valid after a rename or move inside one location.
// A null target drops references to the entry and anything beneath it.
export function retarget(
  refs: Ref[],
  id: string,
  from: string,
  to: string | null,
): Ref[] {
  return refs.flatMap((r) => {
    const inside = r.path.startsWith(from + "/");
    if (r.id !== id || (r.path !== from && !inside)) return [r];
    if (to === null) return [];
    const path = to + r.path.slice(from.length);
    return [
      inside
        ? { ...r, path }
        : { ...r, path, entry: { ...r.entry, Name: to.split("/").pop()! } },
    ];
  });
}

// Plans a folder copy from a breadth-first listing with relative names:
// the folders to create, parents first, and one source/target pair per file.
export function planFolderCopy(rows: Entry[], source: Place, root: string) {
  for (const r of rows)
    if (
      r.Name.split("/").some((part) => !part || part === "." || part === "..")
    )
      throw Error("Folder contains a name that cannot be copied.");
  return {
    folders: [
      root,
      ...rows.filter((r) => r.Dir).map((r) => root + "/" + r.Name),
    ],
    files: rows
      .filter((r) => !r.Dir)
      .map((r) => ({
        src: {
          id: source.id,
          path: source.path + "/" + r.Name,
          entry: { ...r, Name: r.Name.split("/").pop()! },
        },
        path: root + "/" + r.Name,
      })),
    size: rows.reduce((n, r) => n + (r.Dir ? 0 : r.Size), 0),
  };
}
