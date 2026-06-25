import { describe, expect, it } from "vitest";
import { slugify, slugifyInput } from "./slug";

describe("slugify", () => {
	it("lowercases, dashes invalid runs, trims both ends", () => {
		expect(slugify("My NextJS Project")).toBe("my-nextjs-project");
		expect(slugify("  Hello, World!  ")).toBe("hello-world");
		expect(slugify("a__b  c")).toBe("a-b-c");
		expect(slugify("--Trim--")).toBe("trim");
		expect(slugify("!!!")).toBe("");
		expect(slugify("Café déjà")).toBe("caf-d-j"); // non-ascii stripped
	});
});

describe("slugifyInput", () => {
	it("keeps a single trailing dash so the next word can be typed", () => {
		expect(slugifyInput("foo ")).toBe("foo-");
		expect(slugifyInput("foo bar")).toBe("foo-bar");
	});
	it("collapses repeated dashes and strips leading dashes", () => {
		expect(slugifyInput("foo   bar")).toBe("foo-bar");
		expect(slugifyInput("foo---bar")).toBe("foo-bar");
		expect(slugifyInput("--foo")).toBe("foo");
		expect(slugifyInput("foo - bar")).toBe("foo-bar");
	});
	it("lowercases and drops invalid characters", () => {
		expect(slugifyInput("Foo@Bar.baz")).toBe("foo-bar-baz");
	});
});
