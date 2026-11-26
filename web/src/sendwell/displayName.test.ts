import { describe, expect, it } from "vitest";
import { appNameError } from "@/lib/displayName";

describe("app names may not pass for Sendwell", () => {
    it.each(["Sendwell", "S e n d w e l l", "5endwell", "$endwe11", "Sеndwеll", "SendvvelI", "Warmbly Sync"])("refuses %s", (name) => {
        expect(appNameError("Name", name)).toMatch(/cannot include Sendwell/);
    });

    it.each(["Send Grid", "Acme Outreach", "Wellsend"])("accepts %s", (name) => {
        expect(appNameError("Name", name)).toBeNull();
    });

    it("keeps an existing name editable", () => {
        expect(appNameError("Name", "Sendwell", "Sendwell")).toBeNull();
    });
});
