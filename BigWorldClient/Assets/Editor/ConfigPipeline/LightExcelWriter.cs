using System.Collections.Generic;
using System.IO;
using System.IO.Compression;
using System.Linq;
using System.Xml.Linq;

namespace BigWorldClient
{
    public static class LightExcelWriter
    {
        public static void WriteCells(string path, string sheet, List<(int Row, int Column, string Value)> changes)
        {
            if (changes.Count == 0) return;
            string tmp = path + ".tmp";
            File.Copy(path, tmp, true);
            try
            {
                using (var zip = ZipFile.Open(tmp, ZipArchiveMode.Update))
                {
                    string target = LightExcel.SheetPath(zip, sheet);
                    var entry = LightExcel.FindEntry(zip, target)
                        ?? throw new InvalidDataException($"找不到工作表 {sheet}");
                    using var stream = entry.Open();
                    var doc = XDocument.Load(stream);
                    XNamespace ns = doc.Root.Name.Namespace;
                    var rows = doc.Root.Element(ns + "sheetData").Elements(ns + "row").ToDictionary(r => (int)r.Attribute("r"));
                    foreach (var (rowNo, column, value) in changes)
                    {
                        var row = rows[rowNo];
                        string address = ColLetter(column) + rowNo;
                        var cells = row.Elements(ns + "c");
                        var cell = cells.FirstOrDefault(c => (string)c.Attribute("r") == address);
                        if (cell == null)
                        {
                            cell = new XElement(ns + "c", new XAttribute("r", address));
                            var next = cells.FirstOrDefault(c => LightExcel.ParseColumnReference((string)c.Attribute("r"), 0) > column);
                            if (next == null) row.Add(cell);
                            else next.AddBeforeSelf(cell);
                        }
                        cell.SetAttributeValue("t", "inlineStr");
                        cell.ReplaceNodes(new XElement(ns + "is", new XElement(ns + "t", value)));
                    }
                    stream.Position = 0;
                    stream.SetLength(0);
                    doc.Save(stream, SaveOptions.DisableFormatting);
                }
                File.Replace(tmp, path, null);
            }
            finally
            {
                if (File.Exists(tmp)) File.Delete(tmp);
            }
        }

        static string ColLetter(int n)
        {
            string letters = "";
            while (n > 0)
            {
                n--;
                letters = (char)('A' + n % 26) + letters;
                n /= 26;
            }
            return letters;
        }
    }
}
