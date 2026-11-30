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
            .os_tag = .wasi,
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

    const run_cmd = b.addSystemCommand(&[_][]const u8{
        "npx",
        "--loglevel=error",
        "--yes",
        "wasm4",
        "run",
        "--no-open",
        "--no-qr",
    });
    run_cmd.addFileArg2(exe.getEmittedBin(), .{});
    run_cmd.addPassthruArgs();
    run_cmd.step.dependOn(b.getInstallStep());

    const run_step = b.step("run", "Run the cart in WASM-4");
    run_step.dependOn(&run_cmd.step);
}
