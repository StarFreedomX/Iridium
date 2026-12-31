/** A card's paper: the hand's, its shadow. */
const SHEET = "relative flex aspect-[152/208] min-w-0 flex-col overflow-hidden rounded-[16px] bg-paper text-left text-ink";
export const LIFT = `${SHEET} outline-none select-none transition-[transform,box-shadow] duration-(--dur-2) ease-(--ease-out) shadow-[0_3px_10px_rgba(0,0,0,0.12),0_0_0_0.5px_var(--edge)] hover:-translate-y-1 hover:shadow-[0_10px_24px_rgba(0,0,0,0.16),0_0_0_0.5px_var(--edge)]`;
/** A card that is a key itself, focused: raised, ringed. */
export const LIFT_KEY = "focus-visible:-translate-y-1 focus-visible:ring-2 focus-visible:ring-ink/30";
