import { useEffect, useRef, type ReactNode } from "react";

type Props = { title: string; text?: string; children?: ReactNode; acts?: ReactNode; onClose: () => void };

/** A panel at the right, over the shaded page. The browser keeps the keyboard inside and closes it on Escape. On a phone it comes up from the bottom, with its buttons under the thumb. */
export function Dialog({ title, text, children, acts, onClose }: Props) {
  const ref = useRef<HTMLDialogElement>(null);
  useEffect(() => {
    const dialog = ref.current;
    if (dialog && !dialog.open) dialog.showModal();
    return () => dialog?.close();
  }, []);
  return (
    <dialog ref={ref} className="sheet over" aria-label={title} onCancel={(event) => { event.preventDefault(); onClose(); }}>
      <h2>{title}</h2>
      {text ? <p>{text}</p> : null}
      {children}
      {acts ? <div className="acts bottom">{acts}</div> : null}
    </dialog>
  );
}
