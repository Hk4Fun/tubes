# home-manager module for tubes.
#
# Usage (consumer flake):
#   inputs.tubes.url = "github:guildencrantz/tubes";
#   # in the home-manager config that imports this module:
#   programs.tubes = {
#     enable = true;
#     settings = { ... };        # written to ~/.config/tubes.yaml
#     environmentVariables = {   # e.g. for gpg-agent ssh forwarding
#       SSH_AUTH_SOCK = "...";
#     };
#   };
#
# tubes is a macOS systray app, so the module only activates on Darwin and
# runs the binary as a per-user launchd agent (RunAtLoad, KeepAlive on
# crash/failed exit).
self: { config, lib, pkgs, ... }:
let
  cfg = config.programs.tubes;
  system = pkgs.stdenv.hostPlatform.system;
in
{
  options.programs.tubes = {
    enable = lib.mkEnableOption "tubes, the SSH tunnel systray manager";

    package = lib.mkOption {
      type = lib.types.package;
      default =
        (self.packages.${system} or { }).default
        or (throw "tubes: no flake package for ${system} (darwin only)");
      defaultText = lib.literalExpression "tubes.packages.\${system}.default";
      description = "The tubes package to install.";
    };

    settings = lib.mkOption {
      type = lib.types.attrsOf lib.types.anything;
      default = { };
      description = "Attributes serialized to ~/.config/tubes.yaml (see the project README for the schema).";
      example = lib.literalExpression ''
        {
          log.level = "debug";
          ssh = [
            {
              Name = "example";
              User = "example";
              Hostname = "example";
              SOCKS5s = [ { Name = "SOCKS5"; Port = "2600"; } ];
            }
          ];
        }
      '';
    };

    environmentVariables = lib.mkOption {
      type = lib.types.attrsOf lib.types.str;
      default = { };
      description = "Extra environment variables for the launchd agent (e.g. SSH_AUTH_SOCK for gpg-agent).";
    };
  };

  config = lib.mkIf (cfg.enable && pkgs.stdenv.hostPlatform.isDarwin) {
    home.packages = [ cfg.package ];

    home.file.".config/tubes.yaml".source =
      (pkgs.formats.yaml { }).generate "tubes.yaml" cfg.settings;

    launchd.agents.tubes = {
      enable = true;
      config = {
        Label = "tubes";
        ProgramArguments = [ "${cfg.package}/bin/tubes" ];
        EnvironmentVariables = cfg.environmentVariables;
        KeepAlive = {
          Crashed = true;
          SuccessfulExit = false;
        };
        RunAtLoad = true;
        StandardOutPath = "${config.home.homeDirectory}/Library/Logs/tubes.stdout.log";
        StandardErrorPath = "${config.home.homeDirectory}/Library/Logs/tubes.stderr.log";
      };
    };
  };
}