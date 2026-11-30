const std = @import("std");

pub fn build(b: *std.Build) !void {
    const optimize = b.option(
        std.lang.Optimize,
        "optimize",
        "Prioritize performance, safety, or binary size",
    ) orelse .small;

    const mod = b.createModule(.{
        .root_source_file = b.path("src/main.zig"),
        .target = b.resolveTargetQuery(.{
            .cpu_arch = .wasm32,
            .os_tag = .freestanding,
        }),
        .optimize = optimize,
    });

    mod.addImport("w4", b.dependency("w4", .{}).module("w4"));

    mod.export_symbol_names = &[_][]const u8{
        "start",
        "update",
    };

    const exe = b.addExecutable(.{
        .name = "cart",
        .root_module = mod,
    });

    exe.entry = .disabled;
    exe.import_memory = true;
    exe.initial_memory = 65536;
    exe.max_memory = 65536;
    exe.stack_size = 14752;

    b.installArtifact(exe);

    const wasm4 = &[_][]const u8{
        "npx",
        "--loglevel=error",
        "--yes",
        "wasm4",
    };

    const run_cmd = b.addSystemCommand(wasm4);
    run_cmd.addArgs(&.{
        "run",
        "--no-open",
        "--no-qr",
        "zig-out/bin/cart.wasm",
    });
    run_cmd.addPassthruArgs();
    run_cmd.step.dependOn(b.getInstallStep());

    const run_step = b.step("run", "Run the cart in WASM-4");
    run_step.dependOn(&run_cmd.step);

    const bundle_name = b.option(
        []const u8,
        "bundle-name",
        "Cart name used for the bundled files",
    ) orelse "cart";

    const bundle_title = b.option(
        []const u8,
        "bundle-title",
        "Game title embedded in the bundles",
    ) orelse "WASM-4 Game";

    const bundle_cmd = b.addSystemCommand(wasm4);
    bundle_cmd.addArgs(&.{
        "bundle",
        "--title",
        bundle_title,
        "--html",
        b.fmt("bundle/{s}.html", .{bundle_name}),
        "--linux",
        b.fmt("bundle/{s}.elf", .{bundle_name}),
        "--windows",
        b.fmt("bundle/{s}.exe", .{bundle_name}),
    });
    bundle_cmd.addFileArg2(exe.getEmittedBin(), .{});
    bundle_cmd.step.dependOn(b.getInstallStep());

    const bundle_step = b.step("bundle", "Bundle the cart for distribution");
    bundle_step.dependOn(&bundle_cmd.step);
}
