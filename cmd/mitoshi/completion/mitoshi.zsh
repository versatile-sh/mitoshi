#compdef mitoshi
# The TAB key for mitoshi in zsh. Put this line into ~/.zshrc, after the one with compinit: source <(mitoshi completion zsh)
_mitoshi() {
	local line name text
	local -a found
	while IFS= read -r line; do
		name=${line%%$'\t'*}
		text=${line#*$'\t'}
		found+=("${name//:/\\:}${text:+:$text}")
	done < <(mitoshi __complete "${(@)words[2,CURRENT]}" 2>/dev/null)
	if (( ${#found} )); then
		_describe mitoshi found
	else
		_files
	fi
}
if [[ $funcstack[1] == _mitoshi ]]; then
	_mitoshi "$@"
else
	compdef _mitoshi mitoshi
fi
