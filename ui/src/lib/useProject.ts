import { useNavigate } from "@tanstack/react-router";
import { useEffect, useState } from "react";
import { ApiError, api, type Project } from "#/lib/api";

// Module-level cache so the project name is available instantly across the
// sidebar + breadcrumbs + page bodies without refetching on every navigation.
const cache = new Map<string, Project>();

/** Drop a project from the cache (e.g. after it's deleted or restored). */
export function invalidateProject(id: string) {
	cache.delete(id);
}

// useProject loads (and caches) a project by id. Returns null while loading or
// when projectId is undefined (e.g. a non-project route). If the project is gone
// or pending deletion (404), it bounces to the projects list — a soft-deleted
// project must not be reachable by URL or via a stale switcher entry.
export function useProject(projectId?: string): Project | null {
	const navigate = useNavigate();
	const [project, setProject] = useState<Project | null>(() =>
		projectId ? (cache.get(projectId) ?? null) : null,
	);

	useEffect(() => {
		if (!projectId) {
			setProject(null);
			return;
		}
		const cached = cache.get(projectId);
		if (cached) {
			setProject(cached);
			return;
		}
		let active = true;
		api
			.getProject(projectId)
			.then((p) => {
				cache.set(projectId, p);
				if (active) setProject(p);
			})
			.catch((e) => {
				if (e instanceof ApiError && e.status === 404) {
					cache.delete(projectId);
					if (active) navigate({ to: "/projects" });
				}
			});
		return () => {
			active = false;
		};
	}, [projectId, navigate]);

	return project;
}
