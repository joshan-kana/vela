{ self }:
{
  config,
  lib,
  pkgs,
  ...
}:
let
  cfg = config.programs.vela-tui;
  schema = builtins.fromJSON (builtins.readFile ../apps/tui/config/settings.schema.json);

  validKeybindings =
    rules: values:
    let
      configured = lib.filterAttrs (_: keys: keys != null) values;
      inherit (rules) actions;
      keysFor = id: if builtins.hasAttr id configured then configured.${id} else actions.${id}.defaults;
      isModified = key: builtins.match "(ctrl|alt)\\+.*" key != null;
      validKey =
        key:
        !(builtins.elem key rules.reserved)
        && (
          builtins.elem key rules.special
          || builtins.elem key rules.singleKeys
          || builtins.match "(ctrl|alt)\\+[a-z]" key != null
        );
      conflicts =
        id: other: key:
        let
          a = actions.${id};
          b = actions.${other};
        in
        if (a.modal || b.modal) && a.scope != b.scope then
          (id == "global.help" || other == "global.help") && isModified key
        else
          a.scope == b.scope
          || builtins.elem a.scope [
            "global"
            "navigation"
          ]
          || builtins.elem b.scope [
            "global"
            "navigation"
          ];
      validBinding =
        id: key:
        validKey key
        && !(
          actions.${id}.blocksSearchText
          && builtins.stringLength key == 1
          && !(actions.${id}.allowsSpace && key == " ")
        )
        && lib.all (
          other: id == other || !(conflicts id other key) || !(builtins.elem key (keysFor other))
        ) (builtins.attrNames actions);
    in
    lib.all (id: lib.all (validBinding id) configured.${id}) (builtins.attrNames configured);

  validActions =
    projects:
    let
      actionSchema = schema.properties.actions;
      commandSchema = actionSchema.additionalProperties.items.properties.commands;
      commandRules = commandSchema.items."x-required-nonempty";
    in
    lib.all (
      actions:
      let
        shortcuts = map (action: action.shortcut) actions;
      in
      (
        !(actionSchema."x-unique-shortcuts" or false)
        || builtins.length shortcuts == builtins.length (lib.unique shortcuts)
      )
      && lib.all (
        action:
        builtins.length action.commands >= (commandSchema.minItems or 0)
        && lib.all (
          command:
          lib.all (field: command.${field} != null && command.${field} != "") (
            commandRules.${command.type} or [ ]
          )
        ) action.commands
      ) actions
    ) (builtins.attrValues projects);

  settingType =
    definition:
    if definition.type == "string" then
      if definition ? enum then lib.types.enum definition.enum else lib.types.str
    else if definition.type == "integer" then
      if definition ? minimum then
        lib.types.addCheck lib.types.int (value: value >= definition.minimum)
      else
        lib.types.int
    else if definition.type == "boolean" then
      lib.types.bool
    else if definition.type == "array" then
      lib.types.listOf (settingType definition.items)
    else if definition.type == "object" && definition ? properties then
      lib.types.submodule {
        options = settingOptions definition.properties (definition.required or [ ]);
      }
    else if definition.type == "object" && builtins.isAttrs definition.additionalProperties then
      lib.types.attrsOf (settingType definition.additionalProperties)
    else
      throw "Unsupported Vela settings schema definition: ${definition.type}";

  settingOptions =
    properties: required:
    lib.mapAttrs (
      name: definition:
      lib.mkOption (
        {
          type =
            if builtins.elem name required then
              settingType definition
            else
              lib.types.nullOr (settingType definition);
          description = "Vela setting '${name}'.";
        }
        // lib.optionalAttrs (!(builtins.elem name required)) { default = null; }
      )
    ) properties;

  omitUnset =
    value:
    if builtins.isAttrs value then
      lib.filterAttrs (_: item: item != null) (lib.mapAttrs (_: omitUnset) value)
    else if builtins.isList value then
      map omitUnset value
    else
      value;
in
{
  options.programs.vela-tui = {
    enable = lib.mkEnableOption "Vela terminal client";
    package = lib.mkOption {
      type = lib.types.package;
      default = self.packages.${pkgs.stdenv.hostPlatform.system}.vela-tui;
      defaultText = lib.literalExpression "inputs.vela.packages.\${pkgs.stdenv.hostPlatform.system}.vela-tui";
      description = "Vela terminal client package.";
    };
    settings = lib.mkOption {
      type = lib.types.submodule {
        options = settingOptions schema.properties [ ];
      };
      default = { };
      apply =
        settings:
        assert lib.assertMsg (validKeybindings schema.properties.keybindings."x-keybinding-rules" (
          if settings.keybindings == null then { } else settings.keybindings
        )) "Vela keybindings contain invalid or conflicting shortcuts";
        assert lib.assertMsg (validActions (
          if settings.actions == null then { } else settings.actions
        )) "Vela quick actions have invalid commands or duplicate shortcuts";
        settings;
      description = "Declarative Vela preferences. Credentials and mutable session state remain writable outside Nix.";
    };
  };

  config = lib.mkIf cfg.enable {
    home.packages = [ cfg.package ];
    xdg.configFile."vela/tui/managed.json".text = builtins.toJSON (omitUnset cfg.settings);
  };
}
