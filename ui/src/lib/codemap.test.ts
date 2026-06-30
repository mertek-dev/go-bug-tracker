import { describe, expect, it } from "vitest";
import { repoFrameUrl } from "./codemap";

describe("repoFrameUrl", () => {
	it("returns null without repo or filename", () => {
		expect(repoFrameUrl(undefined, "a.ts", 1)).toBeNull();
		expect(repoFrameUrl({ repo_url: "" }, "a.ts", 1)).toBeNull();
		expect(repoFrameUrl({ repo_url: "https://x" }, undefined, 1)).toBeNull();
	});

	it("builds a GitHub blob URL with line anchor", () => {
		expect(
			repoFrameUrl(
				{
					provider: "github",
					repo_url: "https://github.com/org/repo",
					branch: "dev",
				},
				"src/app.ts",
				42,
			),
		).toBe("https://github.com/org/repo/blob/dev/src/app.ts#L42");
	});

	it("builds a GitLab blob URL (/-/blob/) and defaults branch to main", () => {
		expect(
			repoFrameUrl(
				{ provider: "gitlab", repo_url: "https://gitlab.com/org/repo/" },
				"src/app.ts",
				7,
			),
		).toBe("https://gitlab.com/org/repo/-/blob/main/src/app.ts#L7");
	});

	it("strips the configured path prefix and leading slashes", () => {
		expect(
			repoFrameUrl(
				{
					provider: "github",
					repo_url: "https://github.com/o/r",
					path_prefix: "/app/",
				},
				"/app/src/x.go",
				3,
			),
		).toBe("https://github.com/o/r/blob/main/src/x.go#L3");
	});

	it("omits the line anchor when there's no line number", () => {
		expect(
			repoFrameUrl(
				{ provider: "github", repo_url: "https://github.com/o/r" },
				"x.ts",
			),
		).toBe("https://github.com/o/r/blob/main/x.ts");
	});

	it("infers gitlab from the repo host when provider is unset", () => {
		expect(
			repoFrameUrl({ repo_url: "https://gitlab.example.com/o/r" }, "x.ts", 1),
		).toContain("/-/blob/");
	});
});
