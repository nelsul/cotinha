// The sheets and dialogs open over the page (ConfirmDialog, the photo cropper, the notifications
// question). The app's back button and edge swipe close them before anything else.
// mobile/android/app/src/main/res/raw/predictive_back.js tells them apart the same way.
const SHEETS = '[aria-modal="true"], dialog[open], [role="dialog"], [role="alertdialog"]';

/** The open sheets on screen, in page order (the last is usually on top). */
export function openSheets(): HTMLElement[] {
	return [...document.querySelectorAll<HTMLElement>(SHEETS)].filter((el) => el.getClientRects().length > 0);
}
