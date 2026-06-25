import { Check, UserPlus } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import { UserAvatar } from "#/components/UserAvatar";
import type { User } from "#/lib/api";
import { cn } from "#/lib/cn";
import { m } from "#/translate/messages.js";

/**
 * Assignee avatar + picker. Shows the assigned user's avatar (or an empty
 * "assign" affordance) and opens a menu of project users plus "unassign".
 */
export function AssigneePicker({
	assigneeId,
	users,
	onChange,
	disabled,
}: {
	assigneeId?: string;
	users: User[];
	onChange: (userId: string | null) => void;
	disabled?: boolean;
}) {
	const [open, setOpen] = useState(false);
	const ref = useRef<HTMLDivElement>(null);
	const assignee = users.find((u) => u.id === assigneeId);

	useEffect(() => {
		if (!open) return;
		function onDoc(e: MouseEvent) {
			if (ref.current && !ref.current.contains(e.target as Node))
				setOpen(false);
		}
		function onKey(e: KeyboardEvent) {
			if (e.key === "Escape") setOpen(false);
		}
		document.addEventListener("mousedown", onDoc);
		document.addEventListener("keydown", onKey);
		return () => {
			document.removeEventListener("mousedown", onDoc);
			document.removeEventListener("keydown", onKey);
		};
	}, [open]);

	return (
		<div ref={ref} className="relative">
			<button
				type="button"
				disabled={disabled}
				onClick={() => setOpen((v) => !v)}
				title={
					assignee
						? assignee.display_name || assignee.email
						: m.issue_assignee_none()
				}
				aria-label={m.issue_assignee_label()}
				className="grid size-7 cursor-pointer place-items-center rounded-full border border-border border-dashed text-muted hover:border-accent/50 disabled:opacity-50 data-[assigned=true]:border-solid"
				data-assigned={assignee ? "true" : "false"}
			>
				{assignee ? (
					<UserAvatar
						name={assignee.display_name || assignee.email}
						size={24}
					/>
				) : (
					<UserPlus className="size-3.5" />
				)}
			</button>
			{open ? (
				<ul
					// biome-ignore lint/a11y/noNoninteractiveElementToInteractiveRole: lightweight listbox built on a ul
					role="listbox"
					className="absolute right-0 z-30 mt-1 max-h-64 w-52 overflow-auto rounded-md border border-border bg-surface p-1 shadow-lg"
				>
					<li>
						<button
							type="button"
							role="option"
							aria-selected={!assigneeId}
							onClick={() => {
								setOpen(false);
								if (assigneeId) onChange(null);
							}}
							className="flex w-full cursor-pointer items-center gap-2 rounded px-2 py-1.5 text-left text-muted text-sm hover:bg-elevated"
						>
							<span className="grid size-6 place-items-center rounded-full border border-border border-dashed">
								<UserPlus className="size-3" />
							</span>
							{m.issue_assignee_unassign()}
						</button>
					</li>
					{users.map((u) => {
						const selected = u.id === assigneeId;
						return (
							<li key={u.id}>
								<button
									type="button"
									role="option"
									aria-selected={selected}
									onClick={() => {
										setOpen(false);
										if (!selected) onChange(u.id);
									}}
									className={cn(
										"flex w-full cursor-pointer items-center gap-2 rounded px-2 py-1.5 text-left text-sm hover:bg-elevated",
										selected ? "text-fg" : "text-muted",
									)}
								>
									<UserAvatar name={u.display_name || u.email} size={24} />
									<span className="min-w-0 flex-1 truncate">
										{u.display_name || u.email}
									</span>
									{selected ? <Check className="size-3.5 text-accent" /> : null}
								</button>
							</li>
						);
					})}
				</ul>
			) : null}
		</div>
	);
}
