import { Check, UserPlus } from "lucide-react";
import { useRef, useState } from "react";
import { UserAvatar } from "#/components/UserAvatar";
import { Popover } from "#/components/ui/popover";
import { Tooltip } from "#/components/ui/tooltip";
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
	showLabel,
}: {
	assigneeId?: string;
	users: User[];
	onChange: (userId: string | null) => void;
	disabled?: boolean;
	/** Render a labeled secondary button (avatar + name / "Unassigned") instead
	 *  of the compact avatar-only affordance (used in the detail header). */
	showLabel?: boolean;
}) {
	const [open, setOpen] = useState(false);
	const ref = useRef<HTMLDivElement>(null);
	const assignee = users.find((u) => u.id === assigneeId);
	const name = assignee ? assignee.display_name || assignee.email : null;

	return (
		<div ref={ref} className="relative inline-flex">
			<Tooltip content={name ?? m.issue_assignee_none()}>
				{showLabel ? (
					<button
						type="button"
						disabled={disabled}
						onClick={() => setOpen((v) => !v)}
						aria-label={m.issue_assignee_label()}
						className="inline-flex h-8 max-w-44 cursor-pointer items-center gap-1.5 rounded-md border border-border bg-card px-2.5 text-foreground text-xs hover:bg-accent disabled:opacity-50"
						aria-haspopup="listbox"
						aria-expanded={open}
					>
						{assignee ? (
							<UserAvatar name={name ?? ""} size={20} />
						) : (
							<UserPlus className="size-3.5 shrink-0 text-muted-foreground" />
						)}
						<span className="min-w-0 truncate">
							{name ?? m.issue_assignee_none()}
						</span>
					</button>
				) : (
					<button
						type="button"
						disabled={disabled}
						onClick={() => setOpen((v) => !v)}
						aria-label={m.issue_assignee_label()}
						className="grid size-7 cursor-pointer place-items-center rounded-full border border-border border-dashed text-muted-foreground hover:border-primary/50 disabled:opacity-50 data-[assigned=true]:border-solid"
						data-assigned={assignee ? "true" : "false"}
					>
						{assignee ? (
							<UserAvatar name={name ?? ""} size={24} />
						) : (
							<UserPlus className="size-3.5" />
						)}
					</button>
				)}
			</Tooltip>
			<Popover
				open={open}
				onClose={() => setOpen(false)}
				anchorRef={ref}
				className="max-h-64 w-52 overflow-auto rounded-md border border-border bg-card p-1 shadow-lg"
			>
				<ul
					// biome-ignore lint/a11y/noNoninteractiveElementToInteractiveRole: lightweight listbox built on a ul
					role="listbox"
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
							className="flex w-full cursor-pointer items-center gap-2 rounded-sm px-2 py-1.5 text-left text-muted-foreground text-sm hover:bg-accent"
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
										"flex w-full cursor-pointer items-center gap-2 rounded-sm px-2 py-1.5 text-left text-sm hover:bg-accent",
										selected ? "text-foreground" : "text-muted-foreground",
									)}
								>
									<UserAvatar name={u.display_name || u.email} size={24} />
									<span className="min-w-0 flex-1 truncate">
										{u.display_name || u.email}
									</span>
									{selected ? (
										<Check className="size-3.5 text-primary" />
									) : null}
								</button>
							</li>
						);
					})}
				</ul>
			</Popover>
		</div>
	);
}
