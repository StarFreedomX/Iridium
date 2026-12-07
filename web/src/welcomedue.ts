// Whether the welcome (welcome.tsx) is due on this device: kept by gate.js as a login is made
// here; apart from the welcome so that the page's first code does not carry it.
import { kept } from "./ui";

export const WELCOME = "ir-welcome";
export const welcomeDue = () => kept(WELCOME) !== null;
