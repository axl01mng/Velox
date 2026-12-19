package main

import (
	"encoding/base64"
	"fmt"
	"strings"
)

// decoded assigns a name to a variable. The name stays data: only a base64
// alphabet occurs in the command.
func decoded(variable, name string) string {
	return "$" + variable + "=[Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('" + base64.StdEncoding.EncodeToString([]byte(name)) + "')); "
}

// Only validated application names or indices and checked rates reach these policies.
// Only administrator-approved per-session rules in ActiveStore are affected.
func scripts(c settings, id string) (add, remove string) {
	if !c.valid() || len(id) != 32 || strings.Trim(id, "0123456789abcdef") != "" {
		return "", ""
	}
	pre := "$ErrorActionPreference='Stop'; $ProgressPreference='SilentlyContinue'; Import-Module (Join-Path $PSHOME 'Modules\\NetQos\\NetQos.psd1') -ErrorAction Stop; "
	var names []string
	add = pre
	for _, i := range c.Apps {
		name := fmt.Sprintf("Velox-%s-%d", id, i)
		names = append(names, "'"+name+"'")
		add += fmt.Sprintf("New-NetQosPolicy -Name '%s' -PolicyStore ActiveStore -NetworkProfile All -AppPathNameMatchCondition '%s' -ThrottleRateActionBitsPerSecond %d -Confirm:$false -ErrorAction Stop | Out-Null; ", name, catalog.Apps[i][1], c.Rate*1000)
	}
	for i, exe := range c.Extra {
		name := fmt.Sprintf("Velox-%s-extra-%d", id, i)
		names = append(names, "'"+name+"'")
		add += decoded("app", exe) + fmt.Sprintf("New-NetQosPolicy -Name '%s' -PolicyStore ActiveStore -NetworkProfile All -AppPathNameMatchCondition $app -ThrottleRateActionBitsPerSecond %d -Confirm:$false -ErrorAction Stop | Out-Null; ", name, c.Rate*1000)
	}
	// Only UDP traffic of the selected game gets an expedited-forwarding
	// DSCP value. Never change all traffic, a router, or another policy.
	if c.Game > 0 {
		for i, exe := range catalog.Games[c.Game][1:] {
			name := fmt.Sprintf("Velox-%s-game-%d", id, i)
			names = append(names, "'"+name+"'")
			add += fmt.Sprintf("New-NetQosPolicy -Name '%s' -PolicyStore ActiveStore -NetworkProfile All -AppPathNameMatchCondition '%s' -IPProtocolMatchCondition UDP -DSCPAction 46 -Confirm:$false -ErrorAction Stop | Out-Null; ", name, exe)
		}
	}
	if c.Focus != "" {
		add += decoded("target", c.Focus)
		for _, rule := range []struct {
			proto string
			dscp  int
		}{{"UDP", 46}, {"TCP", 34}} {
			name := "Velox-" + id + "-focus-" + rule.proto
			names = append(names, "'"+name+"'")
			add += fmt.Sprintf("New-NetQosPolicy -Name '%s' -PolicyStore ActiveStore -NetworkProfile All -AppPathNameMatchCondition $target -IPProtocolMatchCondition %s -DSCPAction %d -Confirm:$false -ErrorAction Stop | Out-Null; ", name, rule.proto, rule.dscp)
		}
	}
	list := "$names=@(" + strings.Join(names, ",") + "); "
	check := "$all=@(Get-NetQosPolicy -PolicyStore ActiveStore -ErrorAction Stop | ForEach-Object { $_.Name }); "
	add += list + check + "foreach($n in $names) { if($all -notcontains $n){throw 'not confirmed'} }; Write-Output 'verified'"
	remove = pre + list + check + "foreach($n in $names) { if($all -contains $n){Remove-NetQosPolicy -Name $n -PolicyStore ActiveStore -Confirm:$false -ErrorAction Continue} }; " + check + "foreach($n in $names){if($all -contains $n){throw 'cleanup'} }; Write-Output 'verified'"
	return
}
