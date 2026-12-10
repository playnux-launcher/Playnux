/**
 * The long-lived elements of the built-in interface.
 *
 * Every screen reads them from here instead of repeating `byId` lookups, so a
 * renamed ID breaks in one place. All of this markup exists before the bundle
 * runs, which is why the lookups can happen at module load.
 */

import { byId } from "../components/ui";
import { backgroundTrailer } from "../library/media";

// Shared chrome.
export const searchInput = byId<HTMLInputElement>("search");
export const bigPictureButton = byId<HTMLButtonElement>("big-picture-open");
export const viewModeButtons = Array.from(document.querySelectorAll<HTMLButtonElement>(".view-mode"));
export const filterButtons = Array.from(document.querySelectorAll<HTMLButtonElement>(".top-filter-btn"));
export const bigPictureRoot = byId<HTMLElement>("big-picture");
export const bigPictureTransition = byId<HTMLElement>("big-picture-transition");

// Details view and its sidebar list.
export const detailsView = byId<HTMLElement>("details-view");
export const sidebarToggle = byId<HTMLButtonElement>("details-sidebar-toggle");
export const detailsList = byId<HTMLElement>("details-list");
export const detailsCount = byId<HTMLElement>("details-count");
export const detailsHero = byId<HTMLElement>("details-hero");
export const detailsPlaceholder = byId<HTMLElement>("details-placeholder");
export const detailsBody = byId<HTMLElement>("details-body");
export const detailsBg = byId<HTMLImageElement>("details-bg");
export const detailsLogo = byId<HTMLImageElement>("details-logo");
export const detailsTitle = byId<HTMLElement>("details-title");
export const detailsPlay = byId<HTMLButtonElement>("details-play");
export const detailsUninstall = byId<HTMLButtonElement>("details-uninstall");
export const detailsScores = byId<HTMLElement>("details-scores");
export const detailsDescription = byId<HTMLElement>("details-description");
export const detailsFacts = byId<HTMLElement>("details-facts");
export const detailsCompatibility = byId<HTMLElement>("details-compatibility");
export const detailsTrailer = backgroundTrailer(byId("details-hero-video"), byId<HTMLButtonElement>("details-trailer-sound"));

// Grid view.
export const gridView = byId<HTMLElement>("grid-view");
export const gameGrid = byId<HTMLElement>("game-grid");
export const empty = byId<HTMLElement>("empty");
export const emptyTitle = byId<HTMLElement>("empty-title");
export const emptyText = byId<HTMLElement>("empty-text");
export const emptyAction = byId<HTMLButtonElement>("empty-action");
export const skeleton = byId<HTMLElement>("skeleton");
export const sourceFilter = byId<HTMLSelectElement>("source-filter");
export const sectionTitle = byId<HTMLElement>("section-title");
export const gameCount = byId<HTMLElement>("game-count");
export const gridZoom = byId<HTMLInputElement>("grid-zoom");

// Grid drawer.
export const drawer = byId<HTMLElement>("drawer");
export const drawerClose = document.querySelector<HTMLButtonElement>(".drawer-close");
export const drawerCover = byId<HTMLImageElement>("drawer-cover");
export const drawerInitial = byId<HTMLElement>("drawer-initial");
export const drawerSource = byId<HTMLElement>("drawer-source");
export const drawerTitle = byId<HTMLElement>("drawer-title");
export const drawerPlay = byId<HTMLButtonElement>("drawer-play");
export const drawerUninstall = byId<HTMLButtonElement>("drawer-uninstall");
export const drawerInstalled = byId<HTMLElement>("drawer-installed");
export const drawerDescription = byId<HTMLElement>("drawer-description");
export const drawerFacts = byId<HTMLElement>("drawer-facts");
export const drawerCompatibility = byId<HTMLElement>("drawer-compatibility");
export const drawerTrailer = backgroundTrailer(byId("drawer-trailer-background"), byId<HTMLButtonElement>("drawer-trailer-sound"));
