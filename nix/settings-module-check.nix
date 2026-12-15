{ pkgs, self }:
let
  inherit (pkgs) lib;
  evaluate =
    settings:
    lib.evalModules {
      specialArgs = { inherit pkgs; };
      modules = [
        self.homeManagerModules.default
        ({ lib, ... }: {
          options.home.packages = lib.mkOption {
            type = lib.types.listOf lib.types.package;
            default = [ ];
          };
          options.xdg.configFile = lib.mkOption {
            type = lib.types.attrsOf (
              lib.types.submodule {
                options.text = lib.mkOption { type = lib.types.str; };
              }
            );
            default = { };
          };
          config.programs.vela-tui = {
            enable = true;
            inherit settings;
          };
        })
      ];
    };
  managedFile = settings: (evaluate settings).config.xdg.configFile."vela/tui/managed.json".text;
  correct = builtins.fromJSON (managedFile {
    theme = "terminal";
    page_size = 30;
    keybindings."detail.comment" = [ "x" ];
    actions.EX = [
      {
        name = "Resolve";
        shortcut = "r";
        commands = [
          {
            type = "update_field";
            field = "State";
            value = "Done";
          }
          {
            type = "update_board";
            values = [ "Sprint A" ];
          }
        ];
      }
    ];
  });
  validFieldSelection = builtins.fromJSON (managedFile {
    fields_mode = "manual";
    fields = [
      "ID"
      "Summary"
      "Project"
      "Updated"
    ];
  });
  invalidFieldMode = builtins.tryEval (
    builtins.deepSeq (managedFile { fields_mode = "unrecognized"; }) true
  );
  invalidType = builtins.tryEval (builtins.deepSeq (managedFile { page_size = "thirty"; }) true);
  invalidMinimum = builtins.tryEval (builtins.deepSeq (managedFile { page_size = 0; }) true);
  forbiddenSecret = builtins.tryEval (builtins.deepSeq (managedFile { token = "secret"; }) true);
  unknownAction = builtins.tryEval (
    builtins.deepSeq (managedFile {
      keybindings."not.a.real.action" = [ "ctrl+z" ];
    }) true
  );
  unsupportedCommand = builtins.tryEval (
    builtins.deepSeq (managedFile {
      actions.EX = [
        {
          name = "Not executable";
          shortcut = "x";
          commands = [
            {
              type = "field";
              field = "State";
              value = "Done";
            }
          ];
        }
      ];
    }) true
  );
  invalidKeyCollision = builtins.tryEval (
    builtins.deepSeq (managedFile {
      keybindings."detail.comment" = [ "e" ];
    }) true
  );
  invalidTerminalKey = builtins.tryEval (
    builtins.deepSeq (managedFile {
      keybindings."detail.comment" = [ "ctrl+c" ];
    }) true
  );
  invalidTabByte = builtins.tryEval (
    builtins.deepSeq (managedFile {
      keybindings."detail.comment" = [ "\t" ];
    }) true
  );
  invalidCarriageReturn = builtins.tryEval (
    builtins.deepSeq (managedFile {
      keybindings."detail.comment" = [ "\r" ];
    }) true
  );
  invalidUnicodeShortcut = builtins.tryEval (
    builtins.deepSeq (managedFile {
      keybindings."detail.comment" = [ "é" ];
    }) true
  );
  invalidModalKey = builtins.tryEval (
    builtins.deepSeq (managedFile {
      keybindings."form.submit" = [ "s" ];
    }) true
  );
  conflictingOverrides = builtins.tryEval (
    builtins.deepSeq (managedFile {
      keybindings."detail.comment" = [ "x" ];
      keybindings."detail.edit" = [ "x" ];
    }) true
  );
  validSwappedKeys = builtins.tryEval (
    builtins.deepSeq (managedFile {
      keybindings."detail.comment" = [ "e" ];
      keybindings."detail.edit" = [ "c" ];
    }) true
  );
  emptyComment = builtins.tryEval (
    builtins.deepSeq (managedFile {
      actions.EX = [
        {
          name = "Blank";
          shortcut = "b";
          commands = [ { type = "comment"; } ];
        }
      ];
    }) true
  );
  missingField = builtins.tryEval (
    builtins.deepSeq (managedFile {
      actions.EX = [
        {
          name = "Empty field";
          shortcut = "x";
          commands = [
            {
              type = "update_field";
              value = "Done";
            }
          ];
        }
      ];
    }) true
  );
  reservedActionShortcut = builtins.tryEval (
    builtins.deepSeq (managedFile {
      actions.EX = [
        {
          name = "Unreachable";
          shortcut = "esc";
          commands = [
            {
              type = "comment";
              value = "Works";
            }
          ];
        }
      ];
    }) true
  );
  duplicateActionShortcut = builtins.tryEval (
    builtins.deepSeq (managedFile {
      actions.EX = [
        {
          name = "First";
          shortcut = "x";
          commands = [
            {
              type = "comment";
              value = "One";
            }
          ];
        }
        {
          name = "Second";
          shortcut = "x";
          commands = [
            {
              type = "comment";
              value = "Two";
            }
          ];
        }
      ];
    }) true
  );
  noCommands = builtins.tryEval (
    builtins.deepSeq (managedFile {
      actions.EX = [
        {
          name = "Empty";
          shortcut = "x";
          commands = [ ];
        }
      ];
    }) true
  );
  validClearActions = builtins.fromJSON (managedFile {
    actions.EX = [
      {
        name = "Clear";
        shortcut = "x";
        commands = [
          { type = "update_board"; }
          { type = "assign"; }
        ];
      }
    ];
  });
  incompleteAction = builtins.tryEval (
    builtins.deepSeq (managedFile {
      actions.EX = [ { name = "Missing fields"; } ];
    }) true
  );
in
assert correct.page_size == 30;
assert validFieldSelection.fields_mode == "manual";
assert
  validFieldSelection.fields == [
    "ID"
    "Summary"
    "Project"
    "Updated"
  ];
assert correct.keybindings."detail.comment" == [ "x" ];
assert
  correct.actions.EX == [
    {
      name = "Resolve";
      shortcut = "r";
      commands = [
        {
          type = "update_field";
          value = "Done";
          field = "State";
        }
        {
          type = "update_board";
          values = [ "Sprint A" ];
        }
      ];
    }
  ];
assert !(correct ? token);
assert validSwappedKeys.success;
assert builtins.length validClearActions.actions.EX == 1;
assert
  !(
    invalidType.success
    || invalidFieldMode.success
    || invalidMinimum.success
    || forbiddenSecret.success
    || incompleteAction.success
    || unknownAction.success
    || unsupportedCommand.success
    || invalidKeyCollision.success
    || invalidTerminalKey.success
    || invalidTabByte.success
    || invalidCarriageReturn.success
    || invalidUnicodeShortcut.success
    || invalidModalKey.success
    || conflictingOverrides.success
    || emptyComment.success
    || missingField.success
    || reservedActionShortcut.success
    || duplicateActionShortcut.success
    || noCommands.success
  );
pkgs.runCommand "vela-settings-module-check" { } "touch $out"
