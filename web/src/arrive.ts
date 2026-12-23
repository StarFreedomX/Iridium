/** Said once this page is seen whole. Come to from the login page, the browser holds that one over it till then
 *  and fades it out (public/theme.js; kumo, 2026-12-23: no blank between, no parts coming one by one). */
export const arrived = () => void dispatchEvent(new Event("ir-arrived"));
