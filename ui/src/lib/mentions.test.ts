import { describe, expect, it } from "vitest";
import { mentionHandle, splitMentions } from "./mentions";

describe("splitMentions", () => {
	it("splits plain text and @mention segments", () => {
		expect(splitMentions("hey @alice look")).toEqual([
			{ text: "hey ", mention: false },
			{ text: "@alice", mention: true },
			{ text: " look", mention: false },
		]);
	});
	it("handles an email mention and adjacent text", () => {
		expect(splitMentions("@bob@x.com!")).toEqual([
			{ text: "@bob@x.com", mention: true },
			{ text: "!", mention: false },
		]);
	});
	it("returns one plain segment when there are no mentions", () => {
		expect(splitMentions("nothing here")).toEqual([
			{ text: "nothing here", mention: false },
		]);
	});
});

describe("mentionHandle", () => {
	it("uses the email local-part", () => {
		expect(mentionHandle("Alice@Example.com", "Alice")).toBe("Alice");
	});
	it("falls back to display name without spaces", () => {
		expect(mentionHandle("", "Alice Smith")).toBe("AliceSmith");
	});
});
