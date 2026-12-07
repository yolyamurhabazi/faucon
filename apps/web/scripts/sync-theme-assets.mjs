import { cp, lstat, mkdir, realpath, rm, symlink } from "node:fs/promises";
import { dirname, join, relative, resolve, sep } from "node:path";
import { fileURLToPath } from "node:url";

const scriptDirectory = dirname(fileURLToPath(import.meta.url));
const webRoot = resolve(scriptDirectory, "..");
const workspaceRoot = resolve(webRoot, "..", "..");
const destinationRoot = resolve(webRoot, "public", "assets");
const legacyPublicRoot = resolve(process.env.LMS_LEGACY_PUBLIC_DIR ?? join(workspaceRoot, "public"));
const mediaSource = resolve(legacyPublicRoot, "store");
const mediaDestination = resolve(webRoot, "public", "store");

function assertInside(parent, child, label) {
  const pathFromParent = relative(parent, child);
  if (pathFromParent === ".." || pathFromParent.startsWith(`..${sep}`) || resolve(child) === resolve(parent)) {
    throw new Error(`Refusing to write ${label} outside ${parent}`);
  }
}

assertInside(webRoot, destinationRoot, "theme assets");
assertInside(webRoot, mediaDestination, "legacy media mount");

const copies = [
  [join(workspaceRoot, "public", "assets", "design_1", "css"), join(destinationRoot, "design_1", "css")],
  [join(workspaceRoot, "public", "assets", "default", "fonts"), join(destinationRoot, "default", "fonts")],
  [join(workspaceRoot, "public", "assets", "default", "img"), join(destinationRoot, "default", "img")],
  [join(workspaceRoot, "public", "assets", "default", "vendors", "simplebar"), join(destinationRoot, "default", "vendors", "simplebar")],
  [join(workspaceRoot, "public", "assets", "admin", "img", "products"), join(destinationRoot, "admin", "img", "products")],
  [join(workspaceRoot, "public", "assets", "brand"), join(destinationRoot, "brand")],
  [join(workspaceRoot, "vendor", "saade", "blade-iconsax", "resources", "svg"), join(destinationRoot, "iconsax", "linear")],
];

await rm(destinationRoot, { force: true, recursive: true });
await mkdir(destinationRoot, { recursive: true });

for (const [source, destination] of copies) {
  if (destination.endsWith(join("iconsax", "linear"))) {
    await cp(source, destination, {
      recursive: true,
      filter: (entry) => entry === source || /^lin-.*\.svg$/i.test(entry.split(/[\\/]/).at(-1) ?? ""),
    });
    continue;
  }
  await cp(source, destination, { recursive: true });
}

async function ensureMediaMount() {
  const sourceStats = await lstat(mediaSource);
  if (!sourceStats.isDirectory()) {
    throw new Error(`Legacy media source is not a directory: ${mediaSource}`);
  }

  try {
    const destinationStats = await lstat(mediaDestination);
    if (destinationStats.isSymbolicLink()) {
      const [actualSource, actualDestination] = await Promise.all([
        realpath(mediaSource),
        realpath(mediaDestination),
      ]);
      if (actualSource !== actualDestination) {
        throw new Error(`Refusing to replace an existing media link at ${mediaDestination}`);
      }
      return "existing link";
    }
    if (!destinationStats.isDirectory()) {
      throw new Error(`Refusing to replace a non-directory media path at ${mediaDestination}`);
    }

    await cp(mediaSource, mediaDestination, { recursive: true, force: true });
    return "synchronized directory";
  } catch (error) {
    if (error?.code !== "ENOENT") throw error;
  }

  await mkdir(dirname(mediaDestination), { recursive: true });
  try {
    await symlink(mediaSource, mediaDestination, process.platform === "win32" ? "junction" : "dir");
    return process.platform === "win32" ? "Windows junction" : "symbolic link";
  } catch (error) {
    if (!["EPERM", "EACCES", "ENOTSUP", "UNKNOWN"].includes(error?.code)) throw error;
    await mkdir(mediaDestination, { recursive: true });
    await cp(mediaSource, mediaDestination, { recursive: true, force: true });
    return "copied fallback";
  }
}

const mediaMode = await ensureMediaMount();

console.log(`Synchronized the existing LMS theme into ${destinationRoot}`);
console.log(`Exposed legacy media at /store using ${mediaMode}`);
