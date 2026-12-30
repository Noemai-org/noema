import { useEffect, useRef, type ReactNode } from "react";
import css from "./Dialog.module.css";

type Props = { title: string; children: ReactNode; width?: number; top?: number; gap?: number; onClose: () => void };

/** Over the page, with the shade behind it. The browser keeps the keyboard inside and closes it on Escape. */
export function Dialog({ title, children, width = 560, top = 132, gap = 18, onClose }: Props) {
  const ref = useRef<HTMLDialogElement>(null);
  useEffect(() => {
    const dialog = ref.current;
    if (dialog && !dialog.open) dialog.showModal();
    return () => dialog?.close();
  }, []);
  return (
    <dialog ref={ref} className={css.dialog} aria-label={title} style={{ width, marginTop: top }} onCancel={(e) => { e.preventDefault(); onClose(); }}>
      <div className={css.inside} style={{ gap }}>{children}</div>
    </dialog>
  );
}
