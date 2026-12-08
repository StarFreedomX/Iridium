// A face's two popups (docs/前端设计规范.md "点头像弹卡，不换页"): pressed, its card pops from it; the
// right button, or a finger held down, its menu at that point. One of the two open at a time:
// opening the menu shuts the card, opening the card shuts the menu (kumo, 2026-12-08: a command's
// face had both open at once). The one implementation of an agent's face (members.tsx AgentFace),
// a person's (said.tsx Sender) and a command's (page.tsx ScriptGroup): each draws its own card and
// menu from what this gives.
import { useRef, useState } from "react";
import { own, useEver, useLongPress, useMenuAt } from "../ui";

export type Point = { x: number; y: number };
type Ahead = { onPointerEnter?: () => void; onPointerDown?: () => void; onFocus?: () => void };

/** open: what a press opens (a paged card's first page; true for a card of one page). menu:
 *  whether the face has a menu (none: its right button is the browser's). ahead: the props that
 *  fetch what the card and menu draw as the face is pointed at (prefetch.ts useAhead): both whole
 *  as they open. */
export function useFacePop<T = true>({ open, menu = true, ahead }: { open?: T; menu?: boolean; ahead?: Ahead } = {}) {
  const face = useRef<HTMLButtonElement>(null);
  const [card, setCardNow] = useState<T | null>(null);
  const [menuAt, setMenuNow] = useMenuAt();
  // Made as each first opens, kept drawn from then on (ui.tsx useEver).
  const cardEver = useEver(card !== null);
  const menuEver = useEver(menuAt !== null);
  // Whether the card was open as the press on the face began: that press, outside the card, has
  // shut it by the time the click comes, and the click is not to open it again.
  const was = useRef<boolean | null>(null);
  const shut = useRef(0);
  const setCard = (c: T | null) => {
    if (c !== null) setMenuNow(null);
    setCardNow(c);
  };
  const setMenu = (at: Point | null) => {
    if (at) setCardNow(null);
    setMenuNow(at);
  };
  // At the finger held (docs/前端设计规范.md "长按菜单开在手指处"); the click that ends the hold
  // swallowed, and the touch's own mouse press with it (a nonmodal menu not shut by it).
  const lp = useLongPress(setMenu, { suppressTouchClick: true });
  const first = (open ?? true) as T;
  return {
    face,
    /** What the card shows (its page), null shut. */
    card,
    cardEver,
    setCard,
    /** The card's own onOpenChange: a press elsewhere or Esc shuts it. */
    cardChange: (o: boolean) => {
      if (o) return;
      shut.current = performance.now();
      setCardNow(null);
    },
    menuAt,
    menuEver,
    setMenu,
    closeMenu: () => setMenuNow(null),
    /** Spread on the face's button. */
    keys: {
      ref: face,
      ...ahead,
      ...(menu ? lp : {}),
      onPointerDown: (e: React.PointerEvent) => {
        ahead?.onPointerDown?.();
        was.current = card !== null;
        if (menu) lp.onPointerDown(e);
      },
      onClick: () => {
        // A finger's press outside shuts the card before this key hears of it (the card's own
        // dismissal, at the touch): shut by this very press, it is not opened again (kumo,
        // 2026-12-05: on a phone the second press shut it and opened it anew).
        const wasOpen = was.current ?? card !== null;
        was.current = null;
        if (performance.now() - shut.current < 500) return;
        setCard(wasOpen ? null : first);
      },
      onContextMenu: menu
        ? (e: React.MouseEvent) => {
            if (lp.onContextMenu(e) || !own(e)) return;
            e.preventDefault();
            // At the pointer itself: below it, or above when it does not fit (ui.tsx ROOM_SIDE).
            setMenu({ x: e.clientX, y: e.clientY });
          }
        : undefined,
    },
  };
}
