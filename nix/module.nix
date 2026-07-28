{ config, lib, pkgs, ... }:

let cfg = config.services.akafoe-openmensa;
in {
  options.services.akafoe-openmensa = {
    enable = lib.mkEnableOption "OpenMensa-compatible parser server for AKAFOE";
    package = lib.mkOption { type = lib.types.package; };
    port = lib.mkOption { type = lib.types.port; default = 8080; };
    listenAddress = lib.mkOption { type = lib.types.str; default = "127.0.0.1"; };
    refreshTimes = lib.mkOption {
      type = lib.types.listOf lib.types.str;
      default = [ "07:00" "11:00" "14:00" "17:00" ];
      description = "Times to refresh today's menu; responses remain cached for one year.";
    };
    cacheDir = lib.mkOption {
      type = lib.types.str;
      default = "/var/lib/akafoe-openmensa";
      description = "Directory where cached menu responses persist across service restarts and reboots.";
    };
    user = lib.mkOption { type = lib.types.str; default = "akafoe-openmensa"; };
    group = lib.mkOption { type = lib.types.str; default = "akafoe-openmensa"; };
  };
  config = lib.mkIf cfg.enable {
    users.users.${cfg.user} = lib.mkIf (cfg.user == "akafoe-openmensa") { isSystemUser = true; group = cfg.group; };
    users.groups.${cfg.group} = lib.mkIf (cfg.group == "akafoe-openmensa") { };
    systemd.services.akafoe-openmensa = {
      description = "AKAFOE OpenMensa parser";
      wantedBy = [ "multi-user.target" ];
      after = [ "network.target" ];
      serviceConfig = {
        ExecStart = lib.escapeShellArgs [ "${cfg.package}/bin/akafoe-openmensa" "--port" (toString cfg.port) "--listen" cfg.listenAddress "--refresh" (lib.concatStringsSep "," cfg.refreshTimes) "--cache-dir" cfg.cacheDir ];
        User = cfg.user;
        Group = cfg.group;
        Restart = "on-failure";
        RestartSec = "10s";
        StateDirectory = lib.optional (cfg.cacheDir == "/var/lib/akafoe-openmensa") "akafoe-openmensa";
        ReadWritePaths = lib.optional (cfg.cacheDir != "/var/lib/akafoe-openmensa") cfg.cacheDir;
        NoNewPrivileges = true;
        PrivateTmp = true;
        ProtectSystem = "strict";
        ProtectHome = true;
      };
    };
  };
}
