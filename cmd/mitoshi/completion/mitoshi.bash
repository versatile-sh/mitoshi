# The TAB key for mitoshi in bash. Put this line into ~/.bashrc: source <(mitoshi completion bash)
_mitoshi() {
	local line
	COMPREPLY=()
	while IFS= read -r line; do
		COMPREPLY+=("${line%%$'\t'*}")
	done < <(mitoshi __complete "${COMP_WORDS[@]:1:COMP_CWORD}" 2>/dev/null)
}
complete -o bashdefault -o default -F _mitoshi mitoshi
