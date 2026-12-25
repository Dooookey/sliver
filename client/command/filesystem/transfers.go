package filesystem

import (
	"bytes"
	"fmt"
	"strconv"
	"text/tabwriter"
	"time"

	"github.com/bishopfox/sliver/client/command/flags"
	"github.com/bishopfox/sliver/client/console"
	consts "github.com/bishopfox/sliver/client/constants"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// TransfersCommand builds the `transfers` command (list / detail / cancel / clear background transfers).
func TransfersCommand(con *console.SliverClient) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "transfers",
		Short: "List or manage background transfers",
		Long:  "Lists background downloads/uploads started with --background. `transfers <id>` shows detail.",
		Run: func(cmd *cobra.Command, args []string) {
			TransfersCmd(cmd, con, args)
		},
		GroupID: consts.FilesystemHelpGroup,
	}
	flags.Bind("transfers", false, cmd, func(f *pflag.FlagSet) {
		f.BoolP("clear", "C", false, "clear finished background transfers")
		f.IntP("cancel", "k", 0, "cancel a running background transfer")
	})
	return cmd
}

func formatTransferProgress(t console.TransferInfo) string {
	if t.Total > 0 {
		return fmt.Sprintf("%d/%d (%d%%)", t.Done, t.Total, t.Done*100/t.Total)
	}
	return fmt.Sprintf("%d", t.Done)
}

func formatTransferSpeed(t console.TransferInfo) string {
	if t.Speed > 0 {
		return fmt.Sprintf("%.1f MiB/s", t.Speed/1024/1024)
	}
	end := t.End
	if end.IsZero() {
		end = time.Now()
	}
	secs := end.Sub(t.Start).Seconds()
	if secs <= 0 {
		return "-"
	}
	return fmt.Sprintf("%.1f MiB/s", float64(t.Done)/1024/1024/secs)
}

// TransfersCmd handles `transfers [id]`, --cancel and --clear.
func TransfersCmd(cmd *cobra.Command, con *console.SliverClient, args []string) {
	clear, _ := cmd.Flags().GetBool("clear")
	cancel, _ := cmd.Flags().GetInt("cancel")
	if clear {
		n := console.ClearTransfers()
		con.PrintInfof("Cleared %d finished background transfer(s)\n", n)
		return
	}
	if cancel > 0 {
		if console.CancelTransfer(cancel) {
			con.PrintInfof("Cancelled background transfer #%d\n", cancel)
		} else {
			con.PrintErrorf("No such background transfer #%d\n", cancel)
		}
		return
	}
	if len(args) > 0 {
		id, err := strconv.Atoi(args[0])
		if err != nil {
			con.PrintErrorf("Invalid transfer id %q\n", args[0])
			return
		}
		t, ok := console.GetTransfer(id)
		if !ok {
			con.PrintErrorf("No such background transfer #%d\n", id)
			return
		}
		con.Printf("Background transfer #%d\n", t.ID)
		con.Printf("  kind    : %s\n", t.Kind)
		con.Printf("  state   : %s\n", t.State)
		con.Printf("  target  : %s\n", t.Target)
		con.Printf("  remote  : %s\n", t.Remote)
		con.Printf("  local   : %s\n", t.Local)
		con.Printf("  progress: %s\n", formatTransferProgress(t))
		con.Printf("  speed   : %s\n", formatTransferSpeed(t))
		if t.Err != "" {
			con.Printf("  error   : %s\n", t.Err)
		}
		return
	}
	list := console.ListTransfers()
	if len(list) == 0 {
		con.PrintInfof("No background transfers\n")
		return
	}
	var buf bytes.Buffer
	w := tabwriter.NewWriter(&buf, 0, 2, 2, ' ', 0)
	fmt.Fprintln(w, "ID\tKIND\tSTATE\tPROGRESS\tSPEED\tTARGET\tREMOTE -> LOCAL")
	for _, t := range list {
		line := fmt.Sprintf("%s -> %s", t.Remote, t.Local)
		if t.Err != "" {
			line += "  (" + t.Err + ")"
		}
		fmt.Fprintf(w, "#%d\t%s\t%s\t%s\t%s\t%s\t%s\n", t.ID, t.Kind, t.State,
			formatTransferProgress(t), formatTransferSpeed(t), t.Target, line)
	}
	w.Flush()
	con.Printf("%s", buf.String())
}
