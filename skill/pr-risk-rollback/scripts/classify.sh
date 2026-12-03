#!/bin/sh
set -eu

if [ "$#" -lt 1 ]; then
	echo "usage: classify.sh <diff-file>" >&2
	exit 2
fi

diff_file="$1"
if [ ! -f "$diff_file" ] || [ ! -s "$diff_file" ]; then
	echo "error: diff file is missing or empty: $diff_file" >&2
	exit 2
fi

awk '
BEGIN {
	file = ""
	line = 1
	found = 0
	has_files = 0
	total_changed = 0
	has_prod = 0
	prod_file = ""
	has_test = 0
	has_high = 0
	high_file = ""
	has_flag = 0
}
/^\+\+\+ / {
	p = $2
	sub(/^b\//, "", p)
	if (p != "/dev/null" && p != "") {
		file = p
		line = 1
		has_files = 1
		lp = tolower(file)
		 if (lp ~ /_test\.go$/ || lp ~ /\.test\./ || lp ~ /\.spec\./ || lp ~ /(^|\/)tests?\//) {
			has_test = 1
		} else if (lp ~ /\.(go|py|ts|tsx|js|jsx|rs|java|rb|cs)$/) {
			if (has_prod == 0) {
				has_prod = 1
				prod_file = file
			}
		}
		if (lp ~ /(^|\/)(auth|rbac|jwt)(\/|_|-|\.)/ && lp !~ /_test\.go$/) {
			printf "%s:%d: SK014-R03 authentication or permission path modified\n", file, line
			found = 1
			has_high = 1
			if (high_file == "") high_file = file
		}
		if (lp ~ /\.github\/workflows\// || lp ~ /\.gitlab-ci\.yml$/ || lp ~ /(^|\/)jenkinsfile$/) {
			printf "%s:%d: SK014-R06 CI workflow modified\n", file, line
			found = 1
		} else if (lp ~ /\.(tf|tfvars|hcl)$/ || lp ~ /(^|\/)dockerfile/ || (lp ~ /\.(yaml|yml)$/ && lp !~ /openapi|swagger/)) {
			printf "%s:%d: SK014-R02 configuration or infrastructure file modified\n", file, line
			found = 1
		}
	}
	next
}
/^\+/ && !/^\+\+\+/ {
	total_changed++
	content = substr($0, 2)
	lc = tolower(content)
	if (lc ~ /(feature_flag|featureflag|isenabled|is_enabled|ff_)/) {
		has_flag = 1
	}
	lp = tolower(file)
	if (lp ~ /\.sql$/ || lp ~ /migrations\// || lp ~ /migrate\//) {
		if (lc ~ /drop[ 	]+(table|column|index|schema|constraint)/ || lc ~ /alter[ 	]+.*type[ 	]+/ || (lc ~ /not[ 	]+null/ && lc !~ /default/)) {
			printf "%s:%d: SK014-R01 destructive SQL migration statement\n", file, line
			found = 1
			has_high = 1
			if (high_file == "") high_file = file
		}
	}
	if ((lp ~ /openapi/ || lp ~ /swagger/ || lp ~ /\.proto$/) && lc ~ /(required:|tenant_id|rpc[ 	]+)/) {
		printf "%s:%d: SK014-R04 public API contract modified\n", file, line
		found = 1
		has_high = 1
		if (high_file == "") high_file = file
	}
	line++
	next
}
/^-/ && !/^---/ {
	total_changed++
	next
}
END {
	if (has_files == 0) {
		exit 2
	}
	if (total_changed > 800) {
		printf "%s:1: SK014-R07 diff exceeds 800 changed lines\n", file
		found = 1
	}
	if (has_prod == 1 && has_test == 0) {
		printf "%s:1: SK014-R08 production code modified without tests\n", prod_file
		found = 1
	}
	if (has_high == 1 && has_flag == 0) {
		printf "%s:1: SK014-R09 high-risk change without feature flag\n", high_file
		found = 1
	}
	if (found == 1) {
		exit 1
	}
	exit 0
}
' "$diff_file"
