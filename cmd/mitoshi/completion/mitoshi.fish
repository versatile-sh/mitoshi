# The TAB key for mitoshi in fish. Write this to ~/.config/fish/completions/mitoshi.fish
function __mitoshi_complete
	set -l typed (commandline -opc)
	set -e typed[1]
	set -l word (commandline -ct)
	mitoshi __complete $typed "$word" 2>/dev/null
end
complete -c mitoshi -f -n 'count (__mitoshi_complete) >/dev/null' -a '(__mitoshi_complete)'
