package cmd

import (
	"fmt"
	"os"

	"github.com/compgen-io/tabl/textfile"
	"github.com/spf13/cobra"
)

func init() {
	// lessCmd.Flags().BoolVarP(&ShowLineNum, "show-linenum", "L", false, "Show line number")
	lessCmd.Flags().BoolVar(&NoHeader, "no-header", false, "File has no header")
	lessCmd.Flags().BoolVar(&HeaderComment, "header-comment", false, "The header is the last commented line")
	lessCmd.Flags().BoolVar(&IsCSV, "csv", false, "The file is a CSV file")
	lessCmd.Flags().BoolVar(&IsParquet, "parquet", false, "The file is a Parquet file")
	lessCmd.Flags().StringVar(&NAString, "na", "", "Value shown for NULL cells (Parquet)")
	lessCmd.Flags().IntVar(&MinWidth, "min", 0, "Minimum column width")
	lessCmd.Flags().IntVar(&MaxWidth, "max", 0, "Maximum column width")
	lessCmd.Flags().IntVar(&WidthPct, "width-pct", textfile.DefaultWidthPercentile, widthPctHelp)
	lessCmd.Flags().BoolVar(&Expand, "expand", false, "Start in expand mode: narrow columns, the highlighted one full width (toggle with 'e')")
	rootCmd.AddCommand(lessCmd)
}

var lessCmd = &cobra.Command{
	Use:   "less",
	Short: "Page through a tabular file",
	Args: func(cmd *cobra.Command, args []string) error {
		if len(args) > 0 && args[0] != "-" {
			_, err := os.Stat(args[0])
			if os.IsNotExist(err) {
				return fmt.Errorf("Missing file: %s", args[0])
			}
		}
		return checkWidthPct()
	},
	Run: func(cmd *cobra.Command, args []string) {
		if len(args) == 0 {
			args = []string{"-"}
		}
		txt, err := openReader(cmd, args[0])
		if err != nil {
			er(err)
		}

		textfile.NewTextPager(txt).
			WithShowLineNum(ShowLineNum).
			WithMaxWidth(MaxWidth).
			WithMinWidth(MinWidth).
			WithWidthPercentile(WidthPct).
			WithExpand(Expand).
			Show()
	},
}
