{
  lib,
  stdenv,
  buildGoModule,
  makeWrapper,
  gh,
  xdg-utils,
  terminal-notifier,
  version ? "dev",
}:

buildGoModule {
  pname = "review_requested_reminder";
  inherit version;

  src = lib.fileset.toSource {
    root = ./..;
    fileset = lib.fileset.unions [
      ../go.mod
      ../go.sum
      ../main.go
      ../internal
    ];
  };

  vendorHash = "sha256-og2HI4BOqq0j1Jw6mO7YrcdkYyG7S7LkUvDSVrZTGmY=";

  # The Linux tray talks D-Bus in pure Go; macOS needs cgo for AppKit.
  env.CGO_ENABLED = if stdenv.hostPlatform.isDarwin then "1" else "0";

  ldflags = [
    "-s"
    "-w"
    "-X main.version=${version}"
  ];

  nativeBuildInputs = [ makeWrapper ];

  # gh, the URL opener and the clickable-notification helper are runtime
  # dependencies. They are appended to PATH so user-installed versions win.
  postInstall = ''
    wrapProgram $out/bin/review_requested_reminder \
      --suffix PATH : ${
        lib.makeBinPath (
          [ gh ]
          ++ lib.optionals stdenv.hostPlatform.isLinux [ xdg-utils ]
          ++ lib.optionals stdenv.hostPlatform.isDarwin [ terminal-notifier ]
        )
      }
  '';

  meta = {
    description = "Menu bar / system tray reminder for GitHub PRs awaiting your review";
    homepage = "https://github.com/opsidao/review_requested_reminder";
    mainProgram = "review_requested_reminder";
    platforms = lib.platforms.linux ++ lib.platforms.darwin;
  };
}
