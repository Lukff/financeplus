// The color and icon a profile is told apart by. The ids are the ones internal/ledgers accepts; the
// first of each is the default, stored as "".
import Baby from "@lucide/svelte/icons/baby";
import Briefcase from "@lucide/svelte/icons/briefcase";
import FlaskConical from "@lucide/svelte/icons/flask-conical";
import GraduationCap from "@lucide/svelte/icons/graduation-cap";
import Heart from "@lucide/svelte/icons/heart";
import House from "@lucide/svelte/icons/house";
import PiggyBank from "@lucide/svelte/icons/piggy-bank";
import Plane from "@lucide/svelte/icons/plane";
import Store from "@lucide/svelte/icons/store";
import User from "@lucide/svelte/icons/user";
import Users from "@lucide/svelte/icons/users";
import Wallet from "@lucide/svelte/icons/wallet";
import { m } from "$lib/paraglide/messages";

export const PROFILE_COLORS = [
  { id: "violet", label: () => m.look_color_violet() },
  { id: "blue", label: () => m.look_color_blue() },
  { id: "green", label: () => m.look_color_green() },
  { id: "orange", label: () => m.look_color_orange() },
  { id: "pink", label: () => m.look_color_pink() },
  { id: "cyan", label: () => m.look_color_cyan() },
];

export const PROFILE_ICONS = [
  { id: "user", icon: User, label: () => m.look_icon_user() },
  { id: "users", icon: Users, label: () => m.look_icon_users() },
  { id: "house", icon: House, label: () => m.look_icon_house() },
  { id: "briefcase", icon: Briefcase, label: () => m.look_icon_briefcase() },
  { id: "wallet", icon: Wallet, label: () => m.look_icon_wallet() },
  { id: "piggy-bank", icon: PiggyBank, label: () => m.look_icon_piggy_bank() },
  { id: "graduation-cap", icon: GraduationCap, label: () => m.look_icon_graduation_cap() },
  { id: "heart", icon: Heart, label: () => m.look_icon_heart() },
  { id: "baby", icon: Baby, label: () => m.look_icon_baby() },
  { id: "plane", icon: Plane, label: () => m.look_icon_plane() },
  { id: "store", icon: Store, label: () => m.look_icon_store() },
  { id: "flask-conical", icon: FlaskConical, label: () => m.look_icon_flask() },
];

export const profileColor = (id: string | undefined) =>
  (PROFILE_COLORS.find((c) => c.id === id) ?? PROFILE_COLORS[0]).id;
export const profileIcon = (id: string | undefined) => PROFILE_ICONS.find((i) => i.id === id) ?? PROFILE_ICONS[0];
