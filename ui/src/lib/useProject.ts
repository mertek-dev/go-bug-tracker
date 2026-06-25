import { useEffect, useState } from "react";
import { api, type Project } from "#/lib/api";

// Module-level cache so the project name is available instantly across the
// sidebar + breadcrumbs + page bodies without refetching on every navigation.
const cache = new Map<string, Project>();

// useProject loads (and caches) a project by id. Returns null while loading or
// when projectId is undefined (e.g. a non-project route).
export function useProject(projectId?: string): Project | null {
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
			.catch(() => {});
		return () => {
			active = false;
		};
	}, [projectId]);

	return project;
}
