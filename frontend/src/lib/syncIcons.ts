import type { LucideIcon } from "@lucide/svelte";
import CircleCheck from "@lucide/svelte/icons/circle-check";
import CloudDownload from "@lucide/svelte/icons/cloud-download";
import CloudOff from "@lucide/svelte/icons/cloud-off";
import CloudUpload from "@lucide/svelte/icons/cloud-upload";
import FolderX from "@lucide/svelte/icons/folder-x";
import GitCompareArrows from "@lucide/svelte/icons/git-compare-arrows";
import TriangleAlert from "@lucide/svelte/icons/triangle-alert";
import type { SyncIconName } from "./sync";

export const syncIcons: Record<SyncIconName, LucideIcon> = {
  check: CircleCheck,
  upload: CloudUpload,
  download: CloudDownload,
  compare: GitCompareArrows,
  "cloud-off": CloudOff,
  alert: TriangleAlert,
  "folder-x": FolderX,
};
